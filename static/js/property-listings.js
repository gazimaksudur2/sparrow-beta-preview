(() => {
  "use strict";

  const listingResults = document.querySelector(".listing-results");
  const loadMoreControl = document.querySelector("#listing-load-more");
  const listings = document.querySelector("#property-listing-cards");
  const listingGrid = listings?.closest(".property-listing-grid");
  const skeleton = listingResults?.querySelector("[data-listings-skeleton]");
  const emptyState = listingResults?.querySelector("[data-listings-empty]");
  const initialError = listingResults?.querySelector("[data-listings-error]");
  const retryButton = listingResults?.querySelector("[data-listings-retry]");
  const summary = document.querySelector("[data-listing-summary]");
  const loadMoreButton = loadMoreControl?.querySelector("[data-load-more-button]");
  const loadingIndicator = loadMoreControl?.querySelector("[data-load-more-loading]");
  const loadMoreStatus = loadMoreControl?.querySelector("[data-load-more-status]");

  let observer;
  const seenURLs = new Set();

  async function loadInitialListings() {
    const requestURL = listingResults?.dataset.initialLoadUrl;
    if (
      !requestURL ||
      !listings ||
      !listingGrid ||
      !skeleton ||
      !emptyState ||
      !initialError ||
      !retryButton ||
      !loadMoreControl ||
      !loadMoreButton
    ) {
      return;
    }

    retryButton.disabled = true;
    initialError.hidden = true;
    listingGrid.hidden = false;
    listingGrid.setAttribute("aria-busy", "true");
    skeleton.hidden = false;
    emptyState.hidden = true;

    try {
      const response = await fetch(requestURL, {
        headers: { Accept: "application/json" },
      });
      if (!response.ok) {
        const failure = await response.json();
        throw new Error(failure.error || `Listing request failed with status ${response.status}`);
      }
      const page = await response.json();
      if (
        typeof page.cards !== "string" ||
        typeof page.nextPageURL !== "string" ||
        typeof page.loadMoreURL !== "string" ||
        !Number.isFinite(page.count) ||
        !Number.isFinite(page.averageRating)
      ) {
        throw new Error("Listing response has an invalid shape");
      }

      const fragmentTemplate = document.createElement("template");
      fragmentTemplate.innerHTML = page.cards;
      listings.replaceChildren(fragmentTemplate.content);
      skeleton.hidden = true;
      listingGrid.setAttribute("aria-busy", "false");
      listings.hidden = !page.cards.trim();
      emptyState.hidden = Boolean(page.cards.trim());
      if (summary) {
        summary.textContent = `${page.count} stays found${
          page.averageRating > 0 ? ` · Average rating ${page.averageRating.toFixed(1)}` : ""
        }`;
      }

      loadMoreControl.dataset.loadMoreUrl = page.loadMoreURL;
      loadMoreButton.href = page.nextPageURL || "#";
      loadMoreButton.hidden = !page.loadMoreURL;
      loadMoreControl.hidden = !page.loadMoreURL;
      if (page.loadMoreURL) {
        seenURLs.add(page.loadMoreURL);
        observer?.observe(loadMoreControl);
      }
    } catch (error) {
      console.error("[property-listings] Could not load initial stays:", error);
      listingGrid.hidden = true;
      listingGrid.setAttribute("aria-busy", "false");
      skeleton.hidden = true;
      initialError.hidden = false;
      if (summary) {
        summary.textContent = "Could not load stays.";
      }
    } finally {
      retryButton.disabled = false;
    }
  }

  if (loadMoreControl && listings && loadMoreButton && loadingIndicator && loadMoreStatus) {
    let loading = false;

    async function loadMore() {
      const requestURL = loadMoreControl.dataset.loadMoreUrl;
      if (!requestURL || loading) {
        return;
      }

      loading = true;
      loadMoreButton.setAttribute("aria-busy", "true");
      loadMoreControl.setAttribute("aria-busy", "true");
      loadMoreButton.hidden = true;
      loadingIndicator.hidden = false;
      // loadMoreStatus.textContent = "Loading more stays...";

      try {
        const response = await fetch(requestURL, {
          headers: { Accept: "application/json" },
        });
        if (!response.ok) {
          const failure = await response.json();
          throw new Error(failure.error || `Listing request failed with status ${response.status}`);
        }
        const page = await response.json();
        if (typeof page.cards !== "string" || typeof page.nextPageURL !== "string") {
          throw new Error("Listing response has an invalid shape");
        }
        const nextPageURL = page.nextPageURL.trim();
        if (nextPageURL && seenURLs.has(nextPageURL)) {
          throw new Error("Listing API returned a repeated pagination cursor");
        }

        const fragmentTemplate = document.createElement("template");
        fragmentTemplate.innerHTML = page.cards;
        const newCards = fragmentTemplate.content.querySelectorAll(".tile-container");
        const loadedCount = listings.querySelectorAll(".tile-container").length;
        newCards.forEach((card, index) => {
          const sequence = loadedCount + index;
          card.id = `js-item-${sequence}`;
          card.dataset.counter = String(sequence);
          card.dataset.index = String(sequence);
        });
        listings.append(fragmentTemplate.content);

        if (!nextPageURL) {
          loadMoreStatus.textContent = newCards.length
            ? `Loaded ${newCards.length} more stays. No more properties.`
            : "No more properties.";
          loadMoreButton.hidden = true;
          loadMoreControl.removeAttribute("data-load-more-url");
          observer?.unobserve(loadMoreControl);
        } else {
          seenURLs.add(nextPageURL);
          loadMoreControl.dataset.loadMoreUrl = nextPageURL;
          loadMoreButton.href = nextPageURL;
          loadMoreStatus.textContent = `Loaded ${newCards.length} more stays.`;
          observer?.observe(loadMoreControl);
        }
      } catch (error) {
        console.error("[property-listings] Could not load more stays:", error);
        loadMoreStatus.textContent = "Could not load more stays. Select Show more stays to retry.";
        observer?.unobserve(loadMoreControl);
      } finally {
        loading = false;
        loadMoreButton.removeAttribute("aria-busy");
        loadMoreControl.removeAttribute("aria-busy");
        loadingIndicator.hidden = true;
        loadMoreButton.hidden = !loadMoreControl.dataset.loadMoreUrl;
      }
    }

    loadMoreButton.addEventListener("click", (event) => {
      event.preventDefault();
      loadMore();
    });

    if ("IntersectionObserver" in window) {
      observer = new IntersectionObserver((entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          loadMore();
        }
      }, { rootMargin: "300px 0px" });
    }
  }

  retryButton?.addEventListener("click", loadInitialListings);
  if (listingResults) {
    loadInitialListings();
  }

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
