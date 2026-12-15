import { Console } from "./screens/Console";
import { Presentation, nextFrom, refusalFrom } from "./screens/Presentation";

// The public presentation answers at the root; the console answers under
// /console, and only with a session.
export function App() {
  const { pathname, search } = window.location;
  if (pathname === "/console" || pathname.startsWith("/console/")) {
    return <Console path={pathname} search={search} />;
  }
  return <Presentation refusal={refusalFrom(search)} next={nextFrom(search)} />;
}
