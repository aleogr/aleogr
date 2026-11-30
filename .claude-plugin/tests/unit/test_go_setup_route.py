"""go_setup: a main.go that is its owner's and already registers the check's route."""
import os
import sys
import tempfile
import unittest

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from helpers import load_skill  # noqa: E402

skill = load_skill("aleogr-stack-go", "go_setup")

LINE = 'mux.HandleFunc("GET /db", dbCheck)'


def has(text):
    with tempfile.TemporaryDirectory() as d:
        name = os.path.join(d, "main.go")
        with open(name, "wb") as f:
            f.write(text.encode("utf-8"))
        return skill.has_route(name)


class TestHasRoute(unittest.TestCase):
    def test_the_line_counts_whatever_surrounds_it(self):
        for text in ("\t" + LINE + "\n", "package main\n\t" + LINE + "\n}\n",
                     "    " + LINE + "   \r\n", 'router.HandleFunc( "GET /db" , dbCheck )\n',
                     "\ts.mux.HandleFunc(\"GET /db\", dbCheck)"):
            with self.subTest(text=text):
                self.assertTrue(has(text))

    def test_what_is_not_the_route(self):
        for text in ("", "package main\n", "\t// " + LINE + "\n",
                     '\tmux.HandleFunc("GET /db", other)\n',
                     '\tmux.HandleFunc("GET /dbx", dbCheck)\n',
                     '\tmux.HandleFunc("POST /db", dbCheck)\n',
                     '\tx := `' + LINE + '`\n',
                     '\tmux.HandleFunc("GET /db", dbCheck) // off\n'):
            with self.subTest(text=text):
                self.assertFalse(has(text))

    def test_a_file_that_cannot_be_read_has_no_route(self):
        self.assertFalse(skill.has_route(os.path.join(tempfile.gettempdir(), "no-such-main.go")))


if __name__ == "__main__":
    unittest.main()
