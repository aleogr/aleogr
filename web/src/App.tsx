import { Presentation, refusalFrom } from "./screens/Presentation";

// The public presentation answers at every address for now. The console,
// under /console, arrives with the session (roadmap step 1.11).
export function App() {
  return <Presentation refusal={refusalFrom(window.location.search)} />;
}
