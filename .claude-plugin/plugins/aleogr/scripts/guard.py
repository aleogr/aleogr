#!/usr/bin/env python3
"""The guard: the hook of the plugin `aleogr` (hooks/hooks.json), run by Claude Code
wherever the plugin is enabled. It reads the hook's JSON on its standard input, runs
nothing and reads no cloud.

- `PreToolUse` on a Bash command:
  rule 1 refuses a command line that destroys or exposes (RULE 1 below);
  rule 2 lets a confirmation (`confirm...=<value>`) reach one of the seven plugins'
  commands only when the owner typed it in the session's last prompt.
- `UserPromptSubmit` keeps the text of the prompt in a private file of the temporary
  folder, by session, for rule 2. It never blocks a prompt.

A refusal is printed as `hookSpecificOutput` with `permissionDecision` `deny` and the
reason, exit 0. No variable of the environment turns anything of the guard off.

The guard is a net, not a wall: it reads a command line. A destructive call inside a
script file, a one-liner of another language or a tool it does not know passes.
"""

import json
import os
import re
import stat
import sys
import time

sys.dont_write_bytecode = True

_here = os.path.dirname(os.path.realpath(__file__))
if _here not in sys.path:
    sys.path.insert(0, _here)

import aleogr_common as common  # noqa: E402

# The seven plugins' commands (`.../bin/<plugin>`); a unit test compares it with the
# folders.
PLUGINS = (
    "aleogr",
    "aleogr-cloud-gcp",
    "aleogr-db-gcp-cloud-sql",
    "aleogr-dns-cloudflare",
    "aleogr-registry-gcp-artifact-registry",
    "aleogr-repo-github",
    "aleogr-stack-go",
)

OWNERS = "This command is the owner's to run, in a terminal."
TYPED = ("The owner types the confirmation as an argument of the command: %s. "
         "A confirmation is never added to a command the owner did not type it for.")

TOOLS = ("gcloud", "gh", "curl", "dropdb")
SHELLS = ("sh", "bash", "zsh", "dash")
MAX_DEPTH = 3  # a string given to a shell inside a string given to a shell, ...

GCLOUD_LEAD = 5
GCLOUD_REFUSED_WORDS = ("delete", "set-iam-policy", "remove-iam-policy-binding",
                        "set-password")
GCLOUD_REFUSED_FLAGS = ("--allow-unauthenticated", "--no-iap", "--no-invoker-iam-check")
GCLOUD_MAPPING_VERBS = ("describe", "list")
GH_REFUSED = (("repo", "delete"), ("repo", "archive"), ("secret", "delete"),
              ("secret", "remove"), ("variable", "delete"), ("variable", "remove"))
CURL_METHODS = ("PUT", "PATCH", "DELETE")
CURL_HOSTS = ("api.cloudflare.com", "googleapis.com")

_DROP_DATABASE = re.compile(r"drop\s+database", re.I)
# What makes a line that cannot be read as shell refused: one of these names in it.
_NAMED = re.compile(r"(?<![A-Za-z0-9_-])(?:gcloud|gh|curl|dropdb|psql)(?![A-Za-z0-9_-])")
_PLUGIN_NAMED = re.compile(r"[/\\]bin[/\\]aleogr")
_CONFIRM = re.compile(r"confirm[A-Za-z0-9]*=")
_SHELL_C = re.compile(r"-[A-Za-z]*c")
_HEREDOC = re.compile(r"<<-?[ \t]*(?:'([^'\n]*)'|\"([^\"\n]*)\"|\\?([A-Za-z0-9_.+-]+))")
_SESSION = re.compile(r"[A-Za-z0-9_-]{1,128}")
_END_MARKS = "`'\").,"

KEPT_FOLDER_PREFIX = "aleogr-guard-"  # + the user's id, under the system temporary folder
KEPT_MAX_AGE = 7 * 24 * 60 * 60
KEPT_MAX_BYTES = 8 * 1024 * 1024


def _name(word):
    """The base name of a command's word, without `.cmd` or `.exe`, whichever way its
    path is written (`/` or `\\`)."""
    return common._tool_name(word.replace("\\", "/"))


class Unreadable(Exception):
    """A line that cannot be read as shell (a quote that never closes)."""


# ---------------------------------------------------------------------------
# Splitting a line


def split_line(line):
    """(commands, nested) of a shell line.

    `commands`: its simple commands, each (words, cut): the words with their quotes
    removed, and `cut` true when a backtick ended it (a command substitution written
    against it). A simple command ends at `;`, `&&`, `||`, `|`, `&`, `(`, `)`, a
    backtick and a line break; `>&` and `&>` are redirections and end nothing.
    `nested`: the texts to split the same way: a double-quoted string that holds a
    backtick or `$(`, and the body of a here-document (but the body given to a plain
    `cat`: a message, not a script).

    A quoted `;` is a word, not the end of a command: this is why the line is not split
    by `shlex` with `punctuation_chars`, which cannot tell the two apart.
    Raises Unreadable on a quote that never closes."""
    commands, nested = [], []
    words = []
    word = None  # the characters of the word being read, or None between two words
    heredocs = []  # (delimiter, the body is a message, commands ended when it was read)
    i, n = 0, len(line)

    def end_word():
        nonlocal word
        if word is not None:
            words.append("".join(word))
            word = None

    def end_command(cut=False):
        nonlocal words
        end_word()
        if words:
            commands.append((words, cut))
        words = []

    while i < n:
        c = line[i]
        if c == "\\":
            if i + 1 < n and line[i + 1] == "\n":
                i += 2
                continue
            if word is None:
                word = []
            if i + 1 < n:
                word.append(line[i + 1])
            i += 2
            continue
        if c == "$" and i + 1 < n and line[i + 1] in "'\"":
            i += 1  # $'...' and $"...": the quotes of a word, as the others
            continue
        if c == "'":
            j = line.find("'", i + 1)
            if j < 0:
                raise Unreadable("a single quote that never closes")
            if word is None:
                word = []
            word.append(line[i + 1:j])
            i = j + 1
            continue
        if c == '"':
            text, substitutes, i = _double_quoted(line, i + 1)
            if word is None:
                word = []
            word.append(text)
            if substitutes:
                nested.append(text)
            continue
        if c == "\n":
            end_word()
            for delimiter, message, ended in heredocs:
                body, i = _heredoc_body(line, i, delimiter)
                if not (message and ended == len(commands)):
                    nested.append(body)
            heredocs = []
            end_command()
            i += 1
            continue
        if c in " \t\r":
            end_word()
            i += 1
            continue
        if c == "<" and line.startswith("<<", i) and not line.startswith("<<<", i):
            m = _HEREDOC.match(line, i)
            if m:
                end_word()
                delimiter = next(g for g in m.groups() if g is not None)
                message = bool(words) and _name(words[0]) == "cat"
                heredocs.append((delimiter, message, len(commands)))
                i = m.end()
                continue
        if c == "&" and ((i > 0 and line[i - 1] == ">")
                         or (i + 1 < n and line[i + 1] == ">")):
            if word is None:
                word = []
            word.append(c)
            i += 1
            continue
        if c in ";|&()":
            end_command()
            i += 1
            continue
        if c == "`":
            end_command(cut=True)
            i += 1
            continue
        if word is None:
            word = []
        word.append(c)
        i += 1
    end_command()
    return commands, nested


def _double_quoted(line, i):
    """(the text, whether it holds a backtick or `$(` that the shell runs, the index
    after the closing quote) of the double-quoted string that begins at `i`."""
    out = []
    substitutes = False
    n = len(line)
    while i < n:
        c = line[i]
        if c == "\\" and i + 1 < n:
            nxt = line[i + 1]
            if nxt == "\n":
                pass
            elif nxt in '"\\$`':
                out.append(nxt)
            else:
                out.append(c + nxt)
            i += 2
            continue
        if c == '"':
            return "".join(out), substitutes, i + 1
        if c == "`" or (c == "$" and i + 1 < n and line[i + 1] == "("):
            substitutes = True
        out.append(c)
        i += 1
    raise Unreadable("a double quote that never closes")


def _heredoc_body(line, i, delimiter):
    """(the body, the index of the line break that ends the delimiter's line, or the
    end) of the here-document whose first line begins after the line break at `i`."""
    start = i + 1
    pos = start
    n = len(line)
    while pos <= n:
        end = line.find("\n", pos)
        if end < 0:
            end = n
        if line[pos:end].strip() == delimiter:
            return line[start:pos], end
        pos = end + 1
    return line[start:], n


# ---------------------------------------------------------------------------
# Rule 1: what destroys or exposes


def _gcloud(rest):
    words = [a for a in rest if not a.startswith("-")]
    while words and words[0] in common.GCLOUD_TRACKS:
        words = words[1:]
    lead = words[:GCLOUD_LEAD]
    for verb in GCLOUD_REFUSED_WORDS:
        if verb in lead:
            return "gcloud ... %s" % verb
    for a in rest:
        if a.startswith("-") and a.split("=", 1)[0].lower() in GCLOUD_REFUSED_FLAGS:
            return "gcloud %s" % a.split("=", 1)[0].lower()
    for flag in ("--member", "--members"):
        for value in common._gcloud_flag_values(rest, flag):
            for member in value.split(","):
                if member.strip().lower() in common._GCLOUD_PUBLIC_MEMBERS:
                    return "gcloud with the member %s" % member.strip()
    if "domain-mappings" in words:
        verb = words[words.index("domain-mappings") + 1:][:1]
        if not verb or verb[0] not in GCLOUD_MAPPING_VERBS:
            return "gcloud domain-mappings other than describe and list"
    return None


def _gh(rest):
    words = [a for a in rest if not a.startswith("-")]
    if tuple(words[:2]) in GH_REFUSED:
        return "gh %s %s" % (words[0], words[1])
    if words[:2] == ["repo", "edit"]:
        if any(a.split("=", 1)[0] == "--visibility" for a in rest):
            return "gh repo edit --visibility"
    if words[:1] == ["api"]:
        method = common._gh_api_method(rest[rest.index("api") + 1:])
        if method and "DELETE" in method:
            return "gh api with the method DELETE"
        if method and method.startswith("a method"):
            return "gh api with %s" % method
    return None


def _curl(rest):
    method = None
    for a in rest:
        value = a
        if a.startswith("--request="):
            value = a[len("--request="):]
        elif a.startswith("-X") and len(a) > 2:
            value = a[2:]
        if value.upper() in CURL_METHODS:
            method = value.upper()
            break
    if method is None:
        return None
    for a in rest:
        for host in CURL_HOSTS:
            if host in a.lower():
                return "curl with the method %s to %s" % (method, host)
    return None


def _rule_1(words):
    """The reason when a simple command holds a refused use of gcloud, gh, curl or
    dropdb: every word whose base name is one of them begins a candidate that runs to
    the command's end."""
    for i, w in enumerate(words):
        tool = _name(w)
        rest = words[i + 1:]
        why = None
        if tool == "gcloud":
            why = _gcloud(rest)
        elif tool == "gh":
            why = _gh(rest)
        elif tool == "curl":
            why = _curl(rest)
        elif tool == "dropdb":
            why = "dropdb"
        if why:
            return "The guard of aleogr refuses %s: it destroys or exposes. %s" % (
                why, OWNERS)
    return None


# ---------------------------------------------------------------------------
# Rule 2: a confirmation passes only when the owner typed it


def typed(argument, prompt):
    """True when `argument` (`confirm...=<value>`) is in `prompt` character for
    character, not preceded by a letter or a digit, and followed by the end, a white
    space, or one of ` ' " ) . , that is itself followed by the end or a white space."""
    if not prompt or not argument:
        return False
    start = prompt.find(argument)
    while start >= 0:
        end = start + len(argument)
        before = prompt[start - 1] if start else ""
        if not before.isalnum():
            after = prompt[end:end + 2]
            if not after or after[0].isspace():
                return True
            if after[0] in _END_MARKS and (len(after) == 1 or after[1].isspace()):
                return True
        start = prompt.find(argument, start + 1)
    return False


def _is_plugin_command(word, first):
    """A word that runs one of the seven plugins' commands: its base name is a plugin's
    and its path holds `/bin/`, or it is the first word of its simple command (the
    command by its bare name or as `./<plugin>`)."""
    if _name(word) not in PLUGINS:
        return False
    return first or "/bin/" in word.replace("\\", "/")


def _rule_2(words, cut, kept_prompt):
    for i, w in enumerate(words):
        if not _is_plugin_command(w, i == 0):
            continue
        rest = words[i + 1:]
        confirmations = [a for a in rest if _CONFIRM.match(a)]
        if cut:
            return ("The guard of aleogr refuses a command of the tooling written with "
                    "a backtick: its arguments cannot be read. " + TYPED
                    % (", ".join(confirmations) or "confirm=..."))
        for a in rest:
            if "$" in a or "`" in a:
                return ("The guard of aleogr refuses a command of the tooling with an "
                        "argument that holds $ or a backtick: its value cannot be "
                        "read. " + TYPED % (", ".join(confirmations) or "confirm=..."))
        for a in confirmations:
            if a.endswith("=") and a.count("=") == 1:
                return ("The guard of aleogr refuses the confirmation %s: it has no "
                        "value. " % a) + TYPED % a
            if kept_prompt is None:
                return ("The guard of aleogr found no prompt of the owner kept for "
                        "this session, so the confirmation %s cannot pass. " % a
                        ) + TYPED % a
            if not typed(a, kept_prompt):
                return ("The owner did not type the confirmation %s in the last "
                        "prompt. " % a) + TYPED % a
    return None


# ---------------------------------------------------------------------------
# The decision


def _unreadable(text, why):
    if _NAMED.search(text) or _DROP_DATABASE.search(text):
        return ("The guard of aleogr cannot read this command line as shell (%s) and "
                "it names gcloud, gh, curl, dropdb or psql. %s" % (why, OWNERS))
    if _PLUGIN_NAMED.search(text) and "confirm" in text:
        return ("The guard of aleogr cannot read this command line as shell (%s) and "
                "it gives a confirmation to a command of the tooling. " % why
                ) + TYPED % "confirm=..."
    return None


def _nested_of(words):
    """The strings a simple command gives to a shell: the word after `-c` of sh, bash,
    zsh or dash, and what follows `eval`."""
    found = []
    for i, w in enumerate(words):
        name = _name(w)
        if name in SHELLS:
            for j in range(i + 1, len(words) - 1):
                if _SHELL_C.fullmatch(words[j]):
                    found.append(words[j + 1])
                    break
        elif name == "eval" and words[i + 1:]:
            found.append(" ".join(words[i + 1:]))
    return found


def _scan(text, kept_prompt, depth):
    if depth > MAX_DEPTH:
        return _unreadable(text, "a shell inside a shell, more than %d deep" % MAX_DEPTH)
    try:
        commands, nested = split_line(text)
    except Unreadable as e:
        return _unreadable(text, str(e))
    for words, cut in commands:
        why = _rule_1(words) or _rule_2(words, cut, kept_prompt)
        if why:
            return why
        nested.extend(_nested_of(words))
    for inner in nested:
        why = _scan(inner, kept_prompt, depth + 1)
        if why:
            return why
    return None


def decide(event, kept_prompt):
    """None when the Bash command of `event` (the JSON of a `PreToolUse` hook) may run,
    or the reason it is refused. `kept_prompt`: the session's last prompt, or None when
    none is kept. Pure: it reads nothing but its arguments.
    Raises ValueError when the event is not a Bash command's."""
    if not isinstance(event, dict):
        raise ValueError("the hook's input is not an object")
    if event.get("tool_name", "Bash") != "Bash":
        return None
    tool_input = event.get("tool_input")
    command = tool_input.get("command") if isinstance(tool_input, dict) else None
    if not isinstance(command, str):
        raise ValueError("the hook's input has no command")
    if _DROP_DATABASE.search(command):
        return ("The guard of aleogr refuses a line that holds DROP DATABASE: it "
                "destroys. %s" % OWNERS)
    return _scan(command, kept_prompt, 0)


# ---------------------------------------------------------------------------
# The kept prompt


def _uid():
    return os.getuid() if hasattr(os, "getuid") else None


def _private(st, directory):
    """True when `st` is a real folder (or a regular file), owned by this user, with no
    permission for its group or others. With no user id (Windows): only the kind."""
    kind = stat.S_ISDIR if directory else stat.S_ISREG
    if not kind(st.st_mode):
        return False
    uid = _uid()
    if uid is not None and (st.st_uid != uid or stat.S_IMODE(st.st_mode) & 0o077):
        return False
    return True


def kept_folder(top=None, create=False):
    """The folder of the kept prompts, `<system temporary folder>/aleogr-guard-<uid>`
    (under `top` in the unit tests), or None when it is missing and not `create`, or is
    not private: a link, not a folder, someone else's, or open to the group or others."""
    uid = _uid()
    path = os.path.join(top or common.system_temp_dir(),
                        KEPT_FOLDER_PREFIX + ("user" if uid is None else str(uid)))
    try:
        st = os.lstat(path)
    except FileNotFoundError:
        if not create:
            return None
        try:
            os.mkdir(path, 0o700)
        except FileExistsError:
            pass
        except OSError:
            return None
        try:
            st = os.lstat(path)
        except OSError:
            return None
    except OSError:
        return None
    return path if _private(st, directory=True) else None


def _valid_session(session_id):
    return isinstance(session_id, str) and bool(_SESSION.fullmatch(session_id))


def _sweep(folder, now=None):
    now = time.time() if now is None else now
    try:
        names = os.listdir(folder)
    except OSError:
        return
    for name in names:
        path = os.path.join(folder, name)
        try:
            st = os.lstat(path)
            if stat.S_ISREG(st.st_mode) and now - st.st_mtime > KEPT_MAX_AGE:
                os.unlink(path)
        except OSError:
            pass


def keep_prompt(session_id, prompt, top=None):
    """Keep `prompt` as the last prompt of the session, whole, in a file of mode 0600;
    True when kept. When it cannot be kept, the prompt kept before is removed: a
    confirmation of an older prompt never passes for a newer one."""
    if not _valid_session(session_id):
        return False
    folder = kept_folder(top, create=True)
    if folder is None:
        return False
    _sweep(folder)
    path = os.path.join(folder, session_id)
    scratch = os.path.join(folder, ".%s.%d.tmp" % (session_id, os.getpid()))
    try:
        if not isinstance(prompt, str):
            raise ValueError("no prompt")
        data = prompt.encode("utf-8", "surrogatepass")
        flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0)
        fd = os.open(scratch, flags | getattr(os, "O_BINARY", 0), 0o600)
        with os.fdopen(fd, "wb") as f:
            f.write(data)
        os.replace(scratch, path)
        return True
    except (OSError, ValueError):
        for leftover in (scratch, path):
            try:
                os.unlink(leftover)
            except OSError:
                pass
        return False


def read_kept_prompt(session_id, top=None):
    """The session's last prompt, or None: no valid session, no private folder, no
    private file, or a file that cannot be read."""
    if not _valid_session(session_id):
        return None
    folder = kept_folder(top)
    if folder is None:
        return None
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_BINARY", 0)
    try:
        fd = os.open(os.path.join(folder, session_id), flags)
    except OSError:
        return None
    try:
        with os.fdopen(fd, "rb") as f:
            if not _private(os.fstat(f.fileno()), directory=False):
                return None
            data = f.read(KEPT_MAX_BYTES + 1)
        if len(data) > KEPT_MAX_BYTES:
            return None
        return data.decode("utf-8", "surrogatepass")
    except (OSError, ValueError):
        return None


# ---------------------------------------------------------------------------
# The hook


def deny(reason):
    return json.dumps({"hookSpecificOutput": {
        "hookEventName": "PreToolUse",
        "permissionDecision": "deny",
        "permissionDecisionReason": reason,
    }})


def handle(raw, top=None):
    """The text to print (or None: nothing) for the hook's input `raw` (bytes or text).
    Anything unexpected denies on `PreToolUse` and never blocks on `UserPromptSubmit`."""
    name = None
    try:
        if isinstance(raw, bytes):
            raw = raw.decode("utf-8", "surrogatepass")
        if '"UserPromptSubmit"' in raw:
            name = "UserPromptSubmit"  # even when what follows fails: never blocked
        event = json.loads(raw)
        if not isinstance(event, dict):
            raise ValueError("the hook's input is not an object")
        name = event.get("hook_event_name")
        if name == "UserPromptSubmit":
            keep_prompt(event.get("session_id"), event.get("prompt"), top)
            return None
        if name != "PreToolUse":
            if name is None:
                raise ValueError("the hook's input names no event")
            return None
        why = decide(event, read_kept_prompt(event.get("session_id"), top))
        return deny(why) if why else None
    except Exception as e:  # noqa: BLE001 - the guard fails closed, with the reason
        if name == "UserPromptSubmit":
            return None
        return deny("The guard of aleogr could not read this command (%s: %s), so it "
                    "is refused. %s" % (type(e).__name__, e, OWNERS))


def main(stdin=None, stdout=None, top=None):
    stdin = stdin or getattr(sys.stdin, "buffer", sys.stdin)
    stdout = stdout or sys.stdout
    try:
        raw = stdin.read()
    except Exception:  # noqa: BLE001
        raw = b""
    out = handle(raw, top)
    if out:
        stdout.write(out + "\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
