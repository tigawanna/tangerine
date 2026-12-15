import { describe, expect, it } from "vite-plus/test";
import { backgroundTasks } from "./background-tasks";

const now = new Date(2026, 11, 15, 15, 0).getTime();
const idle = { waiting: 0, delayed: 0, running: 0, dead: 0, oldestWaitMs: 0 };

describe("backgroundTasks", () => {
  it("is empty when nothing runs, even with jobs only retrying later", () => {
    expect(backgroundTasks({ progress: null, stats: { ...idle, delayed: 4 }, now })).toEqual([]);
  });

  it("puts a download before the queue and says what the queue holds", () => {
    const tasks = backgroundTasks({
      progress: { phase: "downloading", file: "gemma.litertlm", bytes: 50 << 20, total: 200 << 20 },
      stats: { ...idle, running: 2, waiting: 5 },
      now,
    });
    expect(tasks.map((task) => task.id)).toEqual(["download", "queue"]);
    expect(tasks[0]).toMatchObject({ percent: 25, detail: "50 MB of 200 MB" });
    expect(tasks[1]?.detail).toBe("2 running, 5 waiting");
  });

  it("reports a pause instead of the queue while it lasts", () => {
    const stats = { ...idle, waiting: 3, pausedUntil: now + 30 * 60_000 };
    const [task] = backgroundTasks({ progress: null, stats, now });
    expect(task).toMatchObject({ id: "paused", state: "paused" });
    expect(task?.detail).toContain("3 jobs wait until");
  });
});
