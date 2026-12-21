(function () {
  const root = document.documentElement;
  const stored = localStorage.getItem("kubepulse-theme");
  const preferred = window.matchMedia("(prefers-color-scheme: dark)").matches
    ? "dark"
    : "light";
  root.dataset.theme = stored || preferred;

  const themeBtn = document.querySelector("[data-theme-toggle]");
  if (themeBtn) {
    const syncThemeLabel = function () {
      themeBtn.textContent = root.dataset.theme === "dark" ? "Light" : "Dark";
      themeBtn.setAttribute(
        "aria-label",
        root.dataset.theme === "dark" ? "Switch to light theme" : "Switch to dark theme"
      );
    };
    syncThemeLabel();
    themeBtn.addEventListener("click", function () {
      root.dataset.theme = root.dataset.theme === "dark" ? "light" : "dark";
      localStorage.setItem("kubepulse-theme", root.dataset.theme);
      syncThemeLabel();
    });
  }

  const menuBtn = document.querySelector("[data-menu-toggle]");
  const nav = document.querySelector("[data-nav]");
  if (menuBtn && nav) {
    menuBtn.addEventListener("click", function () {
      const open = nav.classList.toggle("open");
      menuBtn.setAttribute("aria-expanded", open ? "true" : "false");
    });
    nav.querySelectorAll("a").forEach(function (link) {
      link.addEventListener("click", function () {
        nav.classList.remove("open");
        menuBtn.setAttribute("aria-expanded", "false");
      });
    });
  }

  const examples = {
    top: {
      command: "kubepulse top --demo",
      output:
        "DEMO MODE: synthetic fixtures, not live cluster measurements\n" +
        "POD                          CONTAINER             CPU  CPU REQ     MEMORY    MEM REQ\n" +
        "backend-api-1                app                     -    1000m      526Mi        2Gi\n" +
        "payments-1                   app                     -     500m      906Mi        1Gi\n" +
        "worker-1                     app                     -    2000m     1406Mi        4Gi",
    },
    recommend: {
      command: "kubepulse recommend --demo",
      output:
        "DEMO MODE: synthetic fixtures, not live cluster measurements\n" +
        "WORKLOAD     CONTAINER  CPU REQ  CPU REC  MEM REQ  MEM REC  CONF    RISK\n" +
        "backend-api  app        1000m    23m      2Gi      632Mi    medium  LOW\n" +
        "payments     app        500m     625m     1Gi      -        medium  HIGH\n" +
        "worker       app        2000m    44m      4Gi      1688Mi   medium  LOW\n" +
        "withheld payments/app: observed memory peaks do not justify changing the request\n" +
        "next: kubepulse optimize --dry-run",
    },
    optimize: {
      command: "kubepulse optimize --demo --dry-run",
      output:
        "DEMO MODE: synthetic fixtures, not live cluster measurements\n" +
        "read-only simulation; no workloads or nodes are mutated\n" +
        "solver=bfd headroom=10% confidence=high schedulingComplete=true\n" +
        "underutilized nodes: worker-a, worker-b, worker-c, worker-d, worker-e, worker-f\n" +
        "potentially removable nodes: worker-c, worker-e\n" +
        "  worker-c can drain; reclaim CPU 2000m memory 4000000Ki\n" +
        "    all movable pods have a feasible placement under supported constraints\n" +
        "  worker-e can drain; reclaim CPU 2000m memory 4000000Ki\n" +
        "    all movable pods have a feasible placement under supported constraints\n" +
        "    move batch/trainer-1 from worker-e to worker-a\n" +
        "blocked worker-a:\n" +
        "    pod disruption budget prod/api would be violated\n" +
        "blocked worker-d:\n" +
        "    prod/cache-1 cannot be placed: local or hostPath volume cannot move to another node\n" +
        "blocked worker-f:\n" +
        "    batch/infer-1 cannot be placed: required node affinity does not match\n" +
        "blocked worker-b:\n" +
        "    pod disruption budget prod/api would be violated\n" +
        "node worker-a requested CPU 10% memory 7% stranded CPU 3600m memory 7475712Ki\n" +
        "node worker-b requested CPU 12% memory 8% stranded CPU 3500m memory 7344640Ki\n" +
        "node worker-c requested CPU 0% memory 0% stranded CPU 2000m memory 4000000Ki\n" +
        "node worker-d requested CPU 10% memory 7% stranded CPU 1800m memory 3737856Ki\n" +
        "node worker-e requested CPU 15% memory 7% stranded CPU 1700m memory 3737856Ki\n" +
        "node worker-f requested CPU 10% memory 7% stranded CPU 1800m memory 3737856Ki\n" +
        "reservation reduction: CPU 14400m memory 29330Mi\n" +
        "reclaimable after headroom: CPU 12800m memory 26205Mi\n" +
        "potentially removable infrastructure: CPU 4000m memory 8000000Ki\n" +
        "realized hourly savings: $0.0000\n" +
        "cost: realized financial savings are never claimed by simulation\n" +
        "cost: reservation reduction is not the same as removable infrastructure\n" +
        "cost: no pricing file was provided; financial estimates are omitted\n" +
        "next: kubepulse cost --pricing pricing.json",
    },
  };

  const playground = document.querySelector("[data-playground]");
  if (!playground) {
    return;
  }

  const output = playground.querySelector("[data-output]");
  const commandLabel = playground.querySelector("[data-command]");
  const buttons = playground.querySelectorAll("[data-example]");
  let current = "top";

  function render(key) {
    current = key;
    const example = examples[key];
    commandLabel.textContent = example.command;
    output.textContent = example.output;
    buttons.forEach(function (btn) {
      btn.setAttribute("aria-pressed", btn.dataset.example === key ? "true" : "false");
    });
  }

  buttons.forEach(function (btn) {
    btn.addEventListener("click", function () {
      render(btn.dataset.example);
    });
  });

  const runBtn = playground.querySelector("[data-run]");
  if (runBtn) {
    runBtn.addEventListener("click", function () {
      render(current);
    });
  }

  render("top");
})();
