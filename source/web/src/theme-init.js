(() => {
  const key = "bonghos.theme";
  const choice = localStorage.getItem(key) || "system";
  const dark = choice === "dark" || (choice === "system" && matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.dataset.theme = choice;
  document.documentElement.dataset.resolvedTheme = dark ? "dark" : "light";
  document.documentElement.dataset.corners = localStorage.getItem("bonghos.corners") === "pointy" ? "pointy" : "rounded";
  document.documentElement.dataset.uiSize = localStorage.getItem("bonghos.ui-size.v2") === "compact" ? "compact" : "comfortable";
})();
