(() => {
  "use strict";

  const WISHLIST_KEY = "sparrow.wishlist.v1";
  const CAROUSEL_IMAGES = ["/images/1.jpg", "/images/2.jpg", "/images/3.jpg", "/images/4.jpg"];
  const SLIDE_DELAY_MS = 300;
  const HEART_OUTLINE_SRC = "/static/img/heart-outline.svg";
  const HEART_FILLED_SRC = "/static/img/heartSVG.svg";
  const ARROW_SRC = "/static/img/nextArrowSVG.svg";
  const MAP_MARKER_SRC = "/static/img/location-marker-icon-2.svg";
  const STAR_SRC = "/static/img/starSVG.svg";
  const THUMB_SRC = "/static/img/thumbSVG.svg";
  const MORE_SRC = "/static/img/more.svg";
  const INFO_SRC = "/static/img/info.svg";
  const AWARD_SRC = "/static/img/award.svg";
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

  function initializePropertySearchRedirect() {
    const parseDateRange = (value) => {
      const isoRange = value.match(/(\d{4}-\d{2}-\d{2})\s*(?:-|–|to)\s*(\d{4}-\d{2}-\d{2})/i);
      if (isoRange) {
        return [isoRange[1], isoRange[2]];
      }

      const monthNames = "jan feb mar apr may jun jul aug sep oct nov dec".split(" ");
      const namedRange = value.match(/([a-z]{3,9})\s+(\d{1,2})(?:,?\s+(\d{4}))?\s*(?:-|–|to)\s*([a-z]{3,9})\s+(\d{1,2})(?:,?\s+(\d{4}))?/i);
      const numericRange = value.match(/(\d{1,2})[/-](\d{1,2})(?:[/-](\d{4}))?\s*(?:-|–|to)\s*(\d{1,2})[/-](\d{1,2})(?:[/-](\d{4}))?/i);
      const match = namedRange || numericRange;
      if (!match) {
        return null;
      }

      const startMonth = namedRange
        ? monthNames.indexOf(namedRange[1].slice(0, 3).toLowerCase())
        : Number(numericRange[1]) - 1;
      const startDay = Number(namedRange ? namedRange[2] : numericRange[2]);
      const startYearValue = namedRange ? namedRange[3] : numericRange[3];
      const endMonth = namedRange
        ? monthNames.indexOf(namedRange[4].slice(0, 3).toLowerCase())
        : Number(numericRange[4]) - 1;
      const endDay = Number(namedRange ? namedRange[5] : numericRange[5]);
      const endYearValue = namedRange ? namedRange[6] : numericRange[6];
      const today = new Date();
      let startYear = Number(startYearValue || endYearValue || today.getFullYear());
      let endYear = Number(endYearValue || startYear);

      if (!startYearValue && !endYearValue) {
        const startIsPast = startMonth < today.getMonth() ||
          (startMonth === today.getMonth() && startDay < today.getDate());
        if (startIsPast) {
          startYear += 1;
          endYear = startYear;
        }
      }
      if (!endYearValue && (endMonth < startMonth || (endMonth === startMonth && endDay < startDay))) {
        endYear = startYear + 1;
      }
      if (!startYearValue && endYearValue && startMonth > endMonth) {
        startYear = endYear - 1;
      }

      const toISO = (year, month, day) => {
        const date = new Date(year, month, day);
        if (date.getFullYear() !== year || date.getMonth() !== month || date.getDate() !== day) {
          return null;
        }
        return `${year}-${String(month + 1).padStart(2, "0")}-${String(day).padStart(2, "0")}`;
      };
      const start = toISO(startYear, startMonth, startDay);
      const end = toISO(endYear, endMonth, endDay);
      return start && end ? [start, end] : null;
    };

    document.addEventListener("click", (event) => {
      const target = event.target instanceof Element ? event.target : null;
      const button = target?.closest(".search-submit-btn, .search-property-btn");
      if (!button) {
        return;
      }

      const searchScope = button.closest(".property-search, .property-search-content") || document;
      const findInput = (selectors) => {
        for (const selector of selectors) {
          const input = searchScope.querySelector(selector);
          if (input) {
            return input;
          }
        }
        for (const selector of selectors) {
          const input = document.querySelector(selector);
          if (input) {
            return input;
          }
        }
        return null;
      };
      const destinationInput = findInput([
        'input[name="search"]',
        ".autocomplete-input",
        ".search-dest-input",
        "#location_search",
        'input[aria-label="Destination"]',
      ]);
      const destination = destinationInput?.value?.trim() || "";
      event.preventDefault();
      event.stopImmediatePropagation();

      if (!destination) {
        destinationInput?.focus();
        return;
      }

      const params = new URLSearchParams({ search: destination });
      const datesInput = findInput([".datepicker-input", ".search-datepicker-input", "#date_picker"]);
      const startDateInput = findInput([
        'input[name="dateStart"]',
        'input[name="checkin"]',
        "#checkin",
        "[data-date-start]",
      ]);
      const endDateInput = findInput([
        'input[name="dateEnd"]',
        'input[name="checkout"]',
        "#checkout",
        "[data-date-end]",
      ]);
      const startDate = startDateInput?.value?.trim() || "";
      const endDate = endDateInput?.value?.trim() || "";
      if (startDate && endDate) {
        params.set("dateStart", startDate);
        params.set("dateEnd", endDate);
      } else {
        const dateRange = parseDateRange(datesInput?.value?.trim() || "");
        if (dateRange) {
          params.set("dateStart", dateRange[0]);
          params.set("dateEnd", dateRange[1]);
        }
      }

      const guestsInput = findInput(['input[name="pax"]', ".auto-guest-input", ".search-guest-input", "#guest_picker"]);
      const guests = guestsInput?.value?.match(/\d+/)?.[0] || "2";
      if (guests) {
        params.set("pax", guests);
      }
      window.location.assign(`/refine?${params.toString()}`);
    }, true);
  }

  try {
    wishlist = parseWishlist(window.localStorage.getItem(WISHLIST_KEY));
  } catch (error) {
    storageAvailable = false;
    console.error("Wishlist persistence is unavailable in this browser.", error);
  }

  function makeIcon(src, className) {
    const image = document.createElement("img");
    image.src = src;
    image.alt = "";
    image.className = className;
    image.setAttribute("aria-hidden", "true");
    image.decoding = "async";
    return image;
  }

  function setStaticIcon(image, src) {
    image.src = src;
    image.alt = "";
    image.setAttribute("aria-hidden", "true");
  }

  function normalizeTileIcons(root = document) {
    root.querySelectorAll(".tile-v3 .property-breadcrumb-icon img").forEach((image) => {
      setStaticIcon(image, MAP_MARKER_SRC);
    });

    root.querySelectorAll(".tile-v3 .ratings-stars-img").forEach((image) => {
      const source = `${image.alt} ${image.getAttribute("src") || ""}`;
      const match = source.match(/(?:star-icons-|star)([1-5])(?:\.svg)?(?:[?#].*)?$/i);
      const count = match ? Number(match[1]) : 1;
      const stars = document.createElement("span");
      stars.className = "ratings-stars";
      stars.setAttribute("role", "img");
      stars.setAttribute("aria-label", `${count} star${count === 1 ? "" : "s"} property`);

      for (let index = 0; index < count; index += 1) {
        stars.append(makeIcon(STAR_SRC, "ratings-star"));
      }
      image.replaceWith(stars);
    });

    root.querySelectorAll(".tile-v3 .callout-badge img.icon").forEach((image) => {
      const source = /top 10%/i.test(image.alt) ? AWARD_SRC : STAR_SRC;
      setStaticIcon(image, source);
    });

    root.querySelectorAll(".tile-v3 .review-wrapper img.icon").forEach((image) => {
      setStaticIcon(image, THUMB_SRC);
    });

    root.querySelectorAll(".tile-v3 .amenities ul img").forEach((image) => {
      image.remove();
    });

    root.querySelectorAll(".tile-v3 .amenities-more-btn img").forEach((image) => {
      setStaticIcon(image, MORE_SRC);
    });

    root.querySelectorAll(".tile-v3 .price-info-icon").forEach((container) => {
      container.replaceChildren(makeIcon(INFO_SRC, "price-info-image"));
    });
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
    const heart = control.querySelector("img[data-wishlist-heart]");
    if (heart) {
      heart.src = isFavorite ? HEART_FILLED_SRC : HEART_OUTLINE_SRC;
    }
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
    if (!button.querySelector("img[data-wishlist-heart]")) {
      const heart = makeIcon(HEART_OUTLINE_SRC, "wishlist-heart");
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
    return button;
  }

  function ensureArrow(section, selector, direction) {
    const existing = section.querySelector(selector);
    const button = existing ? convertToButton(existing) : makeArrow(direction);
    button.classList.add("slide-arrow");
    button.classList.toggle("slide-prev", direction === -1);
    button.classList.toggle("slider-next", direction === 1);
    button.setAttribute("aria-label", direction === -1 ? "Previous image" : "Next image");
    button.replaceChildren(makeIcon(ARROW_SRC, "icon"));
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

    const anchor = section.querySelector(".pres__images, .images");
    let image = section.querySelector(".featured-image, img.slides");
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

    let indicators = section.querySelector(".pres__indicators, .indicators");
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
      title: card.querySelector(".property-title, .title a")?.textContent.trim() || image.alt || "Property",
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
    initializePropertySearchRedirect();
    normalizeTileIcons();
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
        const tile = target?.closest(".js-property-tile[data-detail-url]");
        if (tile && !target.closest("a, button, input, select, textarea, label, [role='button']")) {
          window.location.assign(tile.dataset.detailUrl);
        }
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
