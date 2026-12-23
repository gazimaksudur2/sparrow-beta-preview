(() => {
  "use strict";

  const backdrop = document.querySelector("#listing-filter-modal");
  if (!backdrop) {
    return;
  }

  const modal = backdrop.querySelector('[role="dialog"]');
  const form = backdrop.querySelector("form");
  const openers = document.querySelectorAll("[data-open-filters]");
  const closeButton = backdrop.querySelector("[data-close-filters]");

  function openFilters() {
    backdrop.hidden = false;
    document.body.classList.add("filters-open");
    closeButton?.focus();
  }

  function closeFilters() {
    backdrop.hidden = true;
    document.body.classList.remove("filters-open");
  }

  openers.forEach((button) => button.addEventListener("click", openFilters));
  closeButton?.addEventListener("click", closeFilters);

  form?.addEventListener("submit", () => {
    form.querySelectorAll('input[type="number"], input[type="date"], input[name="search"]').forEach((input) => {
      if (!input.value.trim()) {
        input.disabled = true;
      }
    });
  });

  backdrop.addEventListener("click", (event) => {
    if (event.target === backdrop) {
      closeFilters();
    }
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !backdrop.hidden) {
      closeFilters();
    }
  });

  backdrop.querySelectorAll("[data-guest-step]").forEach((button) => {
    button.addEventListener("click", () => {
      const input = backdrop.querySelector('input[name="pax"]');
      if (!input) {
        return;
      }
      const step = Number(button.dataset.guestStep);
      const current = Number(input.value) || 1;
      const min = Number(input.min) || 1;
      const max = Number(input.max) || 50;
      input.value = String(Math.max(min, Math.min(max, current + step)));
      input.dispatchEvent(new Event("change", { bubbles: true }));
    });
  });

  modal?.addEventListener("keydown", (event) => {
    if (event.key !== "Tab") {
      return;
    }
    const focusable = modal.querySelectorAll('button, input, a[href], select, [tabindex]:not([tabindex="-1"])');
    if (focusable.length === 0) {
      return;
    }
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  });
})();
