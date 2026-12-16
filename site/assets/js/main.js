(() => {
  "use strict";

  const REAL_REPO = { owner: "wrm244", repo: "Blink" };
  const API_TIMEOUT_MS = 8000;

  const ARCH_LABELS = {
    arm64: "Apple Silicon",
    amd64: "Intel Mac",
    win64: "Windows x64",
    winarm: "Windows ARM64",
  };

  function getRepo() {
    if (
      window.BLINK_REPO &&
      typeof window.BLINK_REPO.owner === "string" &&
      typeof window.BLINK_REPO.repo === "string"
    ) {
      return window.BLINK_REPO;
    }

    try {
      const host = window.location.hostname;
      const firstSegment = window.location.pathname.split("/").filter(Boolean)[0];
      if (host.endsWith(".github.io") && firstSegment) {
        return { owner: host.split(".")[0], repo: firstSegment };
      }
    } catch (_) {
      // Fall through to the canonical repository.
    }

    return REAL_REPO;
  }

  function detectOS() {
    const platform =
      (navigator.userAgentData &&
        typeof navigator.userAgentData.platform === "string" &&
        navigator.userAgentData.platform) ||
      navigator.platform ||
      navigator.userAgent ||
      "";
    const value = platform.toLowerCase();
    if (value.includes("win")) return "windows";
    if (value.includes("mac") || value.includes("darwin")) return "mac";
    return "other";
  }

  function orderMenuForOS(dl, os) {
    const menu = dl.querySelector(".dl-menu");
    if (!menu) return;

    const order =
      os === "windows"
        ? ["win64", "winarm", "arm64", "amd64"]
        : ["arm64", "amd64", "win64", "winarm"];

    const items = Array.from(menu.querySelectorAll(".dl-item"));
    order.forEach((arch) => {
      const item = items.find((entry) => entry.dataset.arch === arch);
      if (item) menu.appendChild(item);
    });
  }

  function getEnabledItems(dl) {
    return Array.from(dl.querySelectorAll(".dl-item")).filter(
      (item) => !item.disabled
    );
  }

  function pickDefaultArch(dl, os) {
    const preferred =
      os === "windows" ? ["win64", "winarm"] : ["arm64", "amd64"];
    const fallback = ["arm64", "amd64", "win64", "winarm"];
    const enabled = new Set(
      getEnabledItems(dl).map((item) => item.dataset.arch)
    );

    for (const arch of preferred) {
      if (enabled.has(arch)) return arch;
    }
    for (const arch of fallback) {
      if (enabled.has(arch)) return arch;
    }
    return null;
  }

  function setDlArch(dl, arch, fallbackUrl) {
    const main = dl.querySelector(".dl-main");
    if (!main) return;

    const url = (dl._urls && dl._urls[arch]) || fallbackUrl;
    if (url) main.href = url;

    const label = ARCH_LABELS[arch] || arch;
    const archEl = dl.querySelector(".dl-arch");
    if (archEl) archEl.textContent = label;

    dl.querySelectorAll(".dl-item").forEach((item) => {
      const active = item.dataset.arch === arch && !item.disabled;
      item.classList.toggle("is-active", active);
      item.setAttribute("aria-checked", active ? "true" : "false");
    });

    dl._current = arch;
  }

  function closeMenu(dl, restoreFocus) {
    const menu = dl.querySelector(".dl-menu");
    const toggle = dl.querySelector(".dl-toggle");
    if (!menu || !toggle) return;

    menu.hidden = true;
    dl.classList.remove("open");
    toggle.setAttribute("aria-expanded", "false");
    if (restoreFocus) toggle.focus();
  }

  function closeAllMenus(exceptDl) {
    document.querySelectorAll(".dl.open").forEach((dl) => {
      if (dl !== exceptDl) closeMenu(dl, false);
    });
  }

  function openMenu(dl, whichEnd) {
    closeAllMenus(dl);

    const menu = dl.querySelector(".dl-menu");
    const toggle = dl.querySelector(".dl-toggle");
    if (!menu || !toggle) return;

    menu.hidden = false;
    dl.classList.add("open");
    toggle.setAttribute("aria-expanded", "true");

    const items = getEnabledItems(dl);
    if (items.length === 0) return;
    (whichEnd === "last" ? items[items.length - 1] : items[0]).focus();
  }

  function initSplitButtons(dls) {
    dls.forEach((dl) => {
      const menu = dl.querySelector(".dl-menu");
      const toggle = dl.querySelector(".dl-toggle");
      const main = dl.querySelector(".dl-main");
      if (!menu || !toggle) return;

      toggle.addEventListener("click", () => {
        if (dl.classList.contains("open")) {
          closeMenu(dl, false);
        } else {
          openMenu(dl, "first");
        }
      });

      toggle.addEventListener("keydown", (event) => {
        if (event.key === "ArrowDown" || event.key === "ArrowUp") {
          event.preventDefault();
          if (!dl.classList.contains("open")) {
            openMenu(dl, event.key === "ArrowDown" ? "first" : "last");
          } else {
            const items = getEnabledItems(dl);
            if (items.length > 0) {
              (
                event.key === "ArrowDown"
                  ? items[0]
                  : items[items.length - 1]
              ).focus();
            }
          }
        } else if (event.key === "Escape" && dl.classList.contains("open")) {
          event.preventDefault();
          closeMenu(dl, true);
        } else if (event.key === "Tab" && dl.classList.contains("open")) {
          closeMenu(dl, false);
        }
      });

      menu.addEventListener("keydown", (event) => {
        const items = getEnabledItems(dl);
        if (items.length === 0) return;

        const currentIndex = items.indexOf(document.activeElement);
        let nextIndex = null;

        switch (event.key) {
          case "ArrowDown":
            nextIndex = (currentIndex + 1) % items.length;
            break;
          case "ArrowUp":
            nextIndex =
              (currentIndex - 1 + items.length) % items.length;
            break;
          case "Home":
            nextIndex = 0;
            break;
          case "End":
            nextIndex = items.length - 1;
            break;
          case "Escape":
            event.preventDefault();
            closeMenu(dl, true);
            return;
          case "Tab":
            closeMenu(dl, false);
            return;
          default:
            return;
        }

        event.preventDefault();
        items[nextIndex].focus();
      });

      menu.querySelectorAll(".dl-item").forEach((item) => {
        item.addEventListener("click", () => {
          if (item.disabled) return;
          const arch = item.dataset.arch;
          setDlArch(dl, arch, dl._fallbackUrl);
          document.querySelectorAll(".dl").forEach((other) => {
            if (other === dl) return;
            const available = Array.from(
              other.querySelectorAll(".dl-item")
            ).some(
              (otherItem) =>
                otherItem.dataset.arch === arch && !otherItem.disabled
            );
            if (available) setDlArch(other, arch, other._fallbackUrl);
          });
          closeMenu(dl, true);
        });
      });

      if (main) {
        main.addEventListener("click", () => {
          if (dl.classList.contains("open")) closeMenu(dl, false);
        });
      }
    });
  }

  function assetName(asset) {
    return asset && typeof asset.name === "string"
      ? asset.name.toLowerCase()
      : "";
  }

  function findAsset(assets, suffixes) {
    for (const suffix of suffixes) {
      const match = assets.find(
        (asset) =>
          assetName(asset).endsWith(suffix) && asset.browser_download_url
      );
      if (match) return match;
    }
    return null;
  }

  function findMacArmAsset(assets) {
    const specific = findAsset(assets, ["-arm64.dmg", "-aarch64.dmg"]);
    if (specific) return specific;

    return (
      assets.find((asset) => {
        const name = assetName(asset);
        if (!name.endsWith(".dmg") || !asset.browser_download_url) return false;
        return !/(amd64|x64|x86_64|intel|arm64|aarch64)/.test(name);
      }) || null
    );
  }

  function releaseUrls(assets) {
    const arm = findMacArmAsset(assets);
    const intel = findAsset(assets, [
      "-amd64.dmg",
      "-x64.dmg",
      "-x86_64.dmg",
      "-intel.dmg",
    ]);
    const winX64 = findAsset(assets, [
      "-windows-amd64-setup.exe",
      "-windows-x64-setup.exe",
      "-amd64-setup.exe",
      "-x64-setup.exe",
    ]);
    const winArm = findAsset(assets, [
      "-windows-arm64-setup.exe",
      "-arm64-setup.exe",
    ]);

    return {
      arm64: arm ? arm.browser_download_url : null,
      amd64: intel ? intel.browser_download_url : null,
      win64: winX64 ? winX64.browser_download_url : null,
      winarm: winArm ? winArm.browser_download_url : null,
    };
  }

  function applyRelease(dls, os, release, releasesUrl, versionTag) {
    if (!release || typeof release.tag_name !== "string") {
      if (versionTag) versionTag.textContent = "前往 Releases 查看最新版本";
      return;
    }

    if (versionTag) versionTag.textContent = "最新版本 " + release.tag_name;

    const assets = Array.isArray(release.assets) ? release.assets : [];
    const urls = releaseUrls(assets);

    dls.forEach((dl) => {
      dl._urls = {};
      Object.keys(urls).forEach((arch) => {
        dl._urls[arch] = urls[arch] || releasesUrl;
      });

      dl.querySelectorAll(".dl-item").forEach((item) => {
        const arch = item.dataset.arch;
        const missing = !urls[arch];
        item.disabled = missing;
        item.classList.toggle("is-disabled", missing);
        item.setAttribute("aria-disabled", missing ? "true" : "false");
        if (missing) {
          item.classList.remove("is-active");
          item.setAttribute("aria-checked", "false");
        }
      });

      const current = dl._current;
      if (current && urls[current]) {
        setDlArch(dl, current, urls[current]);
        return;
      }

      const next = pickDefaultArch(dl, os);
      if (next) {
        setDlArch(dl, next, urls[next] || releasesUrl);
        return;
      }

      const main = dl.querySelector(".dl-main");
      const archEl = dl.querySelector(".dl-arch");
      if (main) {
        main.href = releasesUrl;
      }
      if (archEl) archEl.textContent = "前往 Releases 选择版本";
      dl._current = null;
    });
  }

  function initDownloads() {
    const { owner, repo } = getRepo();
    const repoUrl = `https://github.com/${owner}/${repo}`;
    const releasesUrl = `${repoUrl}/releases`;
    const os = detectOS();
    const dls = Array.from(document.querySelectorAll(".dl"));
    const versionTag = document.getElementById("version-tag");
    const releasesLink = document.getElementById("releases-link");

    document
      .querySelectorAll('a[href="https://github.com"]')
      .forEach((link) => {
        link.href = repoUrl;
      });

    if (releasesLink) releasesLink.href = releasesUrl;

    dls.forEach((dl) => {
      dl._urls = {};
      dl._fallbackUrl = releasesUrl;
      dl._current = null;
      orderMenuForOS(dl, os);
      setDlArch(dl, os === "windows" ? "win64" : "arm64", releasesUrl);
    });

    initSplitButtons(dls);

    const controller =
      typeof AbortController === "function" ? new AbortController() : null;
    const timeout = controller
      ? window.setTimeout(() => controller.abort(), API_TIMEOUT_MS)
      : null;

    fetch(
      `https://api.github.com/repos/${owner}/${repo}/releases?per_page=1`,
      {
        headers: { Accept: "application/vnd.github+json" },
        signal: controller ? controller.signal : undefined,
      }
    )
      .then((response) => {
        if (!response.ok) throw new Error(`HTTP ${response.status}`);
        return response.json();
      })
      .then((data) => {
        const release = Array.isArray(data) ? data[0] : null;
        applyRelease(dls, os, release, releasesUrl, versionTag);
      })
      .catch((error) => {
        if (versionTag) versionTag.textContent = "前往 Releases 查看最新版本";
        console.warn("Blink: release lookup failed, falling back to Releases.", error);
      })
      .finally(() => {
        if (timeout !== null) window.clearTimeout(timeout);
      });
  }

  function init() {
    document.addEventListener("click", (event) => {
      document.querySelectorAll(".dl.open").forEach((dl) => {
        if (!dl.contains(event.target)) closeMenu(dl, false);
      });
    });

    document.addEventListener("keydown", (event) => {
      if (event.key !== "Escape" || event.defaultPrevented) return;
      const open = document.querySelector(".dl.open");
      if (open) {
        event.preventDefault();
        closeMenu(open, true);
      }
    });

    initDownloads();
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init, { once: true });
  } else {
    init();
  }
})();
