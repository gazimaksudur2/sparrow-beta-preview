(() => {
  "use strict";

  const WISHLIST_KEY = "sparrow.wishlist.v1";
  const CAROUSEL_IMAGES = ["/images/1.jpg", "/images/2.jpg", "/images/3.jpg", "/images/4.jpg"];
  const SLIDE_DELAY_MS = 300;
  const HEART_PATH = "M12 21.35l-1.45-1.32C5.4 15.36 2 12.28 2 8.5 2 5.42 4.42 3 7.5 3c1.74 0 3.41.81 4.5 2.09C13.09 3.81 14.76 3 16.5 3 19.58 3 22 5.42 22 8.5c0 3.78-3.4 6.86-8.55 11.54L12 21.35z";
  const ARROW_PATH = "M8.59 16.59 13.17 12 8.59 7.41 10 6l6 6-6 6z";
  const SVG_NS = "http://www.w3.org/2000/svg";
  const carouselStates = new WeakMap();

  let wishlist = new Set();
  let storageAvailable = true;

  function parseWishlist(serialized) {
    if (serialized === null) {
      return new Set();
    }

    let values;
    try {
      values = JSON.parse(serialized);
    } catch (error) {
      console.error("Stored wishlist is invalid JSON; starting with an empty wishlist.", error);
      return new Set();
    }

    if (!Array.isArray(values) || values.some((id) => typeof id !== "string" || id.length === 0)) {
      console.error("Stored wishlist must be an array of non-empty property IDs.");
      return new Set();
    }

    return new Set(values);
  }

  try {
    wishlist = parseWishlist(window.localStorage.getItem(WISHLIST_KEY));
  } catch (error) {
    storageAvailable = false;
    console.error("Wishlist persistence is unavailable in this browser.", error);
  }

  function makeSvg(className, pathData) {
    const svg = document.createElementNS(SVG_NS, "svg");
    svg.setAttribute("aria-hidden", "true");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("class", className);

    const path = document.createElementNS(SVG_NS, "path");
    path.setAttribute("d", pathData);
    path.setAttribute("fill", "currentColor");
    svg.append(path);
    return svg;
  }

  function convertToButton(element) {
    if (element.tagName === "BUTTON") {
      element.type = "button";
      return element;
    }

    const button = document.createElement("button");
    for (const attribute of element.attributes) {
      button.setAttribute(attribute.name, attribute.value);
    }
    button.type = "button";
    while (element.firstChild) {
      button.append(element.firstChild);
    }
    element.replaceWith(button);
    return button;
  }

  function renderFavorite(control) {
    const isFavorite = wishlist.has(control.dataset.id);
    control.classList.toggle("is-favorite", isFavorite);
    control.setAttribute("aria-pressed", String(isFavorite));
    control.setAttribute("aria-label", isFavorite ? "Remove from wishlist" : "Add to wishlist");
    control.title = isFavorite ? "Remove from wishlist" : "Add to wishlist";

    if (storageAvailable) {
      control.removeAttribute("aria-disabled");
      control.disabled = false;
    } else {
      control.setAttribute("aria-disabled", "true");
      control.title = "Wishlist storage is unavailable";
      control.disabled = true;
    }
  }

  function initializeFavorite(control) {
    const button = convertToButton(control);
    const card = button.closest(".tile-container");
    const propertyId = button.dataset.id || card?.dataset.id;
    if (!propertyId) {
      console.error("Cannot initialize wishlist control without a property ID.", button);
      button.disabled = true;
      return null;
    }

    button.dataset.id = propertyId;
    if (!button.querySelector("[data-wishlist-heart]")) {
      const heart = makeSvg("wishlist-heart", HEART_PATH);
      heart.setAttribute("data-wishlist-heart", "");
      button.replaceChildren(heart);
    }
    renderFavorite(button);
    return button;
  }

  function initializeFavorites(root = document) {
    root.querySelectorAll(".tiles-btn.fav-icon").forEach(initializeFavorite);
  }

  function updateFavoriteControls(propertyId) {
    document.querySelectorAll(".tiles-btn.fav-icon").forEach((control) => {
      if (control.dataset.id === propertyId) {
        renderFavorite(control);
      }
    });
  }

  function animateFavorite(control) {
    control.classList.remove("wishlist-pop");
    void control.offsetWidth;
    control.classList.add("wishlist-pop");
  }

  function makeArrow(direction) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = `slide-arrow ${direction === -1 ? "slide-prev" : "slider-next"}`;
    button.setAttribute("aria-label", direction === -1 ? "Previous image" : "Next image");
    button.append(makeSvg("icon", ARROW_PATH));
    return button;
  }

  function ensureArrow(section, selector, direction) {
    const existing = section.querySelector(selector);
    const button = existing ? convertToButton(existing) : makeArrow(direction);
    button.classList.add("slide-arrow");
    button.classList.toggle("slide-prev", direction === -1);
    button.classList.toggle("slider-next", direction === 1);
    button.setAttribute("aria-label", direction === -1 ? "Previous image" : "Next image");
    if (!existing) {
      section.append(button);
    }
    return button;
  }

  function renderIndicators(indicators, slideCount, activeIndex) {
    indicators.className = "common-tile indicators pres__indicators";
    indicators.setAttribute("aria-hidden", "true");
    indicators.replaceChildren();

    for (let index = 0; index < slideCount; index += 1) {
      const point = document.createElement("span");
      point.className = index === activeIndex ? "point current" : "point";
      point.dataset.slideIndex = String(index);
      indicators.append(point);
    }
  }

  function initializeCarousel(card) {
    const section = card.querySelector(".image-section");
    if (!section) {
      return null;
    }

    const existingState = carouselStates.get(section);
    if (existingState) {
      return existingState;
    }

    const anchor = section.querySelector(".pres__images");
    let image = section.querySelector(".featured-image");
    if (!image && !anchor) {
      console.error("Cannot initialize property carousel without an image link.", card);
      return null;
    }

    const featureImage = image?.getAttribute("src")?.trim() || "";
    const images = [featureImage, ...CAROUSEL_IMAGES].filter(Boolean);
    if (!image) {
      image = document.createElement("img");
      image.className = "pres__images_img featured-image";
      image.decoding = "async";
      image.loading = "lazy";
      image.alt = card.querySelector(".property-title")?.textContent.trim() || "Property";
      anchor.append(image);
    }
    if (!featureImage) {
      image.src = images[0];
    }

    let loader = section.querySelector(".carousel-loader");
    if (!loader) {
      loader = document.createElement("span");
      loader.className = "carousel-loader";
      loader.setAttribute("aria-hidden", "true");
      section.append(loader);
    }

    const previous = ensureArrow(section, ".slide-prev", -1);
    const next = ensureArrow(section, ".slider-next", 1);

    let indicators = section.querySelector(".pres__indicators");
    if (!indicators) {
      indicators = document.createElement("span");
      section.append(indicators);
    }
    renderIndicators(indicators, images.length, 0);

    const state = {
      section,
      image,
      images,
      index: 0,
      timer: null,
      title: card.querySelector(".property-title")?.textContent.trim() || image.alt || "Property",
      indicators,
      previous,
      next,
    };
    updateArrowVisibility(state);
    carouselStates.set(section, state);
    return state;
  }

  function updateArrowVisibility(state) {
    const atFirstImage = state.index === 0;
    const atLastImage = state.index === state.images.length - 1;
    state.previous.hidden = atFirstImage;
    state.previous.disabled = atFirstImage;
    state.next.hidden = atLastImage;
    state.next.disabled = atLastImage;
  }

  function initializeCarousels(root = document) {
    root.querySelectorAll(".tile-container").forEach(initializeCarousel);
  }

  function slide(state, direction) {
    const nextIndex = Math.max(0, Math.min(state.index + direction, state.images.length - 1));
    if (nextIndex === state.index) {
      return;
    }

    if (state.timer !== null) {
      window.clearTimeout(state.timer);
    }
    state.index = nextIndex;
    updateArrowVisibility(state);
    state.section.classList.add("is-loading");
    state.section.setAttribute("aria-busy", "true");
    state.timer = window.setTimeout(() => {
      state.image.src = state.images[state.index];
      state.image.alt = `${state.title} image ${state.index + 1} of ${state.images.length}`;
      renderIndicators(state.indicators, state.images.length, state.index);
      state.section.classList.remove("is-loading");
      state.section.removeAttribute("aria-busy");
      state.timer = null;
    }, SLIDE_DELAY_MS);
  }

  function initialize() {
    initializeFavorites();
    initializeCarousels();

    document.addEventListener("click", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      const favorite = target?.closest(".tiles-btn.fav-icon");
      if (favorite) {
        event.preventDefault();
        event.stopPropagation();

        const button = initializeFavorite(favorite);
        if (!button || !storageAvailable) {
          return;
        }

        const propertyId = button.dataset.id;
        const updated = new Set(wishlist);
        if (updated.has(propertyId)) {
          updated.delete(propertyId);
        } else {
          updated.add(propertyId);
        }

        try {
          window.localStorage.setItem(WISHLIST_KEY, JSON.stringify([...updated]));
        } catch (error) {
          console.error("Could not save wishlist to localStorage.", error);
          return;
        }

        wishlist = updated;
        updateFavoriteControls(propertyId);
        animateFavorite(button);
        return;
      }

      const arrow = target?.closest(".slide-arrow");
      if (!arrow) {
        return;
      }

      event.preventDefault();
      event.stopPropagation();
      const card = arrow.closest(".tile-container");
      const state = card && initializeCarousel(card);
      if (!state) {
        console.error("Could not initialize the property image carousel.", arrow);
        return;
      }
      slide(state, arrow.classList.contains("slide-prev") ? -1 : 1);
    });

    document.addEventListener("keydown", (event) => {
      if (event.key !== "Enter" && event.key !== " ") {
        return;
      }
      const target = event.target instanceof Element ? event.target : null;
      const control = target?.closest(".tiles-btn.fav-icon, .slide-arrow");
      if (!control || control.tagName === "BUTTON") {
        return;
      }
      event.preventDefault();
      control.click();
    });

    document.addEventListener("animationend", (event) => {
      if (event.target instanceof Element && event.target.classList.contains("wishlist-pop")) {
        event.target.classList.remove("wishlist-pop");
      }
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initialize, { once: true });
  } else {
    initialize();
  }
})();
