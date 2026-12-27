(() => {
  const button = document.getElementById("pluginCheck");
  const label = document.getElementById("pluginCheckLabel");
  const version = document.getElementById("pluginVersion");
  const status = document.getElementById("pluginCheckStatus");
  const link = document.getElementById("pluginUpdate");
  const releaseBase = "https://github.com/484198xx/novaemby-reelfootprint/releases/tag/reelfootprint-v";
  const valid = value => typeof value === "string" && /^\d+\.\d+\.\d+$/.test(value);
  let reset;

  function display(state, text, message) {
    button.dataset.state = state;
    label.textContent = text;
    button.title = message;
    button.setAttribute("aria-label", "观影足迹插件 " + version.textContent + "，" + message);
    status.textContent = message;
  }

  async function check(manual) {
    if (button.dataset.state === "checking") return;
    clearTimeout(reset);
    button.setAttribute("aria-disabled", "true");
    button.setAttribute("aria-busy", "true");
    display("checking", "检查中…", "正在检查插件更新");
    try {
      const url = new URL("./update-check", document.baseURI);
      if (manual) url.searchParams.set("refresh", "1");
      const response = await fetch(url, {
        credentials: "same-origin", cache: "no-store",
        headers: { Accept: "application/json" }, signal: AbortSignal.timeout(6000),
      });
      if (!response.ok) throw new Error();
      const result = await response.json();
      if (valid(result.currentVersion)) version.textContent = "v" + result.currentVersion;
      if (result.checked !== true || !valid(result.currentVersion) || !valid(result.latestVersion) ||
          typeof result.updateAvailable !== "boolean") throw new Error();

      const latest = "v" + result.latestVersion;
      if (result.updateAvailable) {
        if (result.releaseURL !== releaseBase + result.latestVersion) throw new Error();
        link.href = result.releaseURL;
        link.textContent = "新版本 " + latest;
        link.title = "查看观影足迹 " + latest + " 的更新记录和安装包";
        link.setAttribute("aria-label", link.title + "（在新窗口打开）");
        link.hidden = false;
        display("available", "检查更新", "发现新版本 " + latest + "，点击重新检查");
      } else {
        link.hidden = true;
        link.removeAttribute("href");
        const text = result.currentVersion === result.latestVersion ? "已是最新" : "暂无更新";
        const message = text + "，公开版本 " + latest + "。点击检查更新";
        display("current", manual ? text : "检查更新", message);
        if (manual) reset = setTimeout(() => { label.textContent = "检查更新"; }, 5000);
      }
    } catch {
      link.hidden = true;
      link.removeAttribute("href");
      display("error", "失败 · 重试", "插件更新检查失败，点击重试");
    } finally {
      button.removeAttribute("aria-busy");
      button.removeAttribute("aria-disabled");
    }
  }

  button.addEventListener("click", () => check(true));
  check(false);
})();
