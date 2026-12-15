import { useEffect, useState } from "react";

type Health = "asking" | "answering" | "silent";

// Skeleton only: it proves that the screen is served and reaches the service.
// The real screens, the themes and the translation files arrive with the
// next steps of the roadmap.
export function App() {
  const [health, setHealth] = useState<Health>("asking");

  useEffect(() => {
    let alive = true;
    fetch("/api/health")
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
      .then((body: { status?: string }) => {
        if (alive) setHealth(body.status === "ok" ? "answering" : "silent");
      })
      .catch(() => {
        if (alive) setHealth("silent");
      });
    return () => {
      alive = false;
    };
  }, []);

  return (
    <main>
      <h1>aleogr</h1>
      <p data-testid="health">{health}</p>
    </main>
  );
}
