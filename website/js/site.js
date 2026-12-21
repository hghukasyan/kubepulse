(function () {
  const root = document.documentElement;
  const stored = localStorage.getItem("kubepulse-theme");
  const preferred = window.matchMedia("(prefers-color-scheme: dark)").matches
    ? "dark"
    : "light";
  const theme = stored === "light" || stored === "dark" ? stored : preferred;
  root.dataset.theme = theme;

  function syncThemeLabel() {
    document.querySelectorAll(".theme-label").forEach(function (label) {
      label.textContent = root.dataset.theme === "dark" ? "Light" : "Dark";
    });
    document.querySelectorAll("[data-theme-toggle]").forEach(function (btn) {
      btn.setAttribute(
        "aria-label",
        root.dataset.theme === "dark" ? "Switch to light theme" : "Switch to dark theme"
      );
    });
  }

  syncThemeLabel();
  document.querySelectorAll("[data-theme-toggle]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      root.dataset.theme = root.dataset.theme === "dark" ? "light" : "dark";
      localStorage.setItem("kubepulse-theme", root.dataset.theme);
      syncThemeLabel();
    });
  });

  const menuBtn = document.querySelector("[data-menu-toggle]");
  const mobileNav = document.getElementById("mobile-nav");
  if (menuBtn && mobileNav) {
    menuBtn.addEventListener("click", function () {
      const open = mobileNav.classList.toggle("open");
      mobileNav.hidden = !open;
      menuBtn.setAttribute("aria-expanded", open ? "true" : "false");
    });
    mobileNav.querySelectorAll("a").forEach(function (link) {
      link.addEventListener("click", function () {
        mobileNav.classList.remove("open");
        mobileNav.hidden = true;
        menuBtn.setAttribute("aria-expanded", "false");
      });
    });
  }

  document.querySelectorAll(".copy-btn[data-copy]").forEach(function (btn) {
    btn.addEventListener("click", async function () {
      const text = btn.getAttribute("data-copy") || "";
      try {
        await navigator.clipboard.writeText(text);
        const label = btn.querySelector(".copy-label");
        const previous = label ? label.textContent : "Copy";
        if (label) label.textContent = "Copied";
        setTimeout(function () {
          if (label) label.textContent = previous;
        }, 1600);
      } catch (e) {}
    });
  });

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

  const exampleSelect = playground.querySelector("[data-term-example]");
  const input = playground.querySelector("[data-term-input]");
  const output = playground.querySelector("[data-term-output]");
  const frame = playground.querySelector("[data-term-frame]");
  let current = "top";

  function render(key) {
    current = key;
    const example = examples[key];
    if (exampleSelect) exampleSelect.value = key;
    if (input) input.value = example.command;
    if (output) output.textContent = example.output;
  }

  function run() {
    const typed = input ? input.value.trim() : examples[current].command;
    if (typed === examples.top.command) return render("top");
    if (typed === examples.recommend.command) return render("recommend");
    if (typed === examples.optimize.command) return render("optimize");
    if (output) {
      output.textContent =
        "DEMO MODE: synthetic fixtures, not live cluster measurements\n" +
        "unknown playground command\n" +
        "try: kubepulse top --demo | kubepulse recommend --demo | kubepulse optimize --demo --dry-run";
    }
  }

  if (exampleSelect) {
    exampleSelect.addEventListener("change", function () {
      render(exampleSelect.value);
    });
  }

  const runBtn = playground.querySelector("[data-term-run]");
  if (runBtn) runBtn.addEventListener("click", run);

  const resetBtn = playground.querySelector("[data-term-reset]");
  if (resetBtn) {
    resetBtn.addEventListener("click", function () {
      render("top");
    });
  }

  const copyBtn = playground.querySelector("[data-term-copy]");
  if (copyBtn) {
    copyBtn.addEventListener("click", async function () {
      try {
        await navigator.clipboard.writeText(output ? output.textContent : "");
      } catch (e) {}
    });
  }

  const fullBtn = playground.querySelector("[data-term-full]");
  if (fullBtn && frame) {
    fullBtn.addEventListener("click", function () {
      const on = frame.classList.toggle("is-full");
      fullBtn.textContent = on ? "Exit full screen" : "Full screen";
    });
  }

  if (input) {
    input.addEventListener("keydown", function (event) {
      if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
        event.preventDefault();
        run();
      }
    });
  }

  render("top");
})();
