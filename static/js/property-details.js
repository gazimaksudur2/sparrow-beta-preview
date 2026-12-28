(() => {
  "use strict";

  const content = document.querySelector("#detail-description-copy");
  const toggle = document.querySelector(".detail-description-toggle");
  if (content && toggle) {
    content.classList.add("is-collapsed");
    toggle.hidden = false;
    toggle.addEventListener("click", () => {
      const expanded = toggle.getAttribute("aria-expanded") !== "true";
      toggle.setAttribute("aria-expanded", String(expanded));
      content.classList.toggle("is-collapsed", !expanded);
      toggle.textContent = expanded ? "Show less" : "Show more";
    });
  }

  const photoViewer = document.querySelector("#property-photo-viewer");
  const openPhotoViewer = document.querySelector("[data-open-photo-viewer]");
  const closePhotoViewer = photoViewer?.querySelector("[data-close-photo-viewer]");
  if (photoViewer && openPhotoViewer && closePhotoViewer) {
    openPhotoViewer.addEventListener("click", () => photoViewer.showModal());
    closePhotoViewer.addEventListener("click", () => photoViewer.close());
    photoViewer.addEventListener("click", (event) => {
      if (event.target === photoViewer) {
        photoViewer.close();
      }
    });
  }
})();
