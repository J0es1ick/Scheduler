function isMiniApp() {
  const launched =
    /(?:^|[#?&])tgWebApp(?:Data|Version|Platform)=/.test(window.location.hash) ||
    "TelegramWebviewProxy" in window ||
    window.parent !== window;
  try {
    if (launched) sessionStorage.setItem("scheduler.mini", "1");
    return launched || sessionStorage.getItem("scheduler.mini") === "1";
  } catch {
    return launched;
  }
}

export async function initializeTelegram() {
  if (window.Telegram?.WebApp || !isMiniApp()) return;
  await new Promise<void>((resolve) => {
    const script = document.createElement("script");
    const timer = window.setTimeout(done, 6000);
    function done() {
      window.clearTimeout(timer);
      script.onload = script.onerror = null;
      resolve();
    }
    script.src = "https://telegram.org/js/telegram-web-app.js";
    script.onload = script.onerror = done;
    document.head.append(script);
  });
}
