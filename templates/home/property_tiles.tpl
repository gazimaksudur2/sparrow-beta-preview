{{range .Listings}}
<div class="pointer tile-container js-property-tile" data-counter="{{.Index}}" data-id="{{.ID}}" data-index="{{.Index}}" data-tiles-block-id="{{$.Component.TilesBlockID}}" data-location="{{$.Component.Keyword}}" {{if $.Component.LinkToDetails}}data-detail-url="{{.DetailURL}}"{{end}} id="js-item-{{.Index}}">
  <div class="property-tiles sp-property-card" id="js-{{.DOMID}}-border">
    <div class="image-section relative">
      <a class="pres__images js-tiles-redirect" href="{{.DetailURL}}" {{if .OpenExternal}}rel="nofollow" target="_blank"{{end}} title="{{.Title}}">
        {{if .Image}}<img alt="{{.Title}}" class="pres__images_img featured-image" decoding="async" loading="lazy" src="{{.Image}}"/>{{end}}
        <span class="common-tile indicators pres__indicators" aria-hidden="true">{{range .SlideIndicators}}<span class="{{.Class}}" data-slide-index="{{.Index}}"></span>{{end}}</span>
      </a>
      <div class="tiles-icons absolute">
        <button class="tiles-btn fav-icon" data-id="{{.ID}}" type="button" aria-label="Add to wishlist" aria-pressed="false" title="Add to wishlist">
          <img alt="" aria-hidden="true" class="wishlist-heart" data-wishlist-heart src="/static/img/heart-outline.svg"/>
        </button>
      </div>
      <span class="carousel-loader" aria-hidden="true"></span>
      <button class="slide-arrow slide-prev" type="button" aria-label="Previous image"><img alt="" aria-hidden="true" class="icon" src="/static/img/nextArrowSVG.svg"/></button>
      <button class="slide-arrow slider-next" type="button" aria-label="Next image"><img alt="" aria-hidden="true" class="icon" src="/static/img/nextArrowSVG.svg"/></button>
    </div>
    <div class="pres__details js-tiles-redirect">
      <div class="tile-meta pres__info info-area text-dark d-flex a-center">
        {{if .Stars}}<span class="pres__stars" role="img" aria-label="{{len .Stars}} star property">{{range .Stars}}<img alt="" aria-hidden="true" class="pres__star" src="/static/img/starSVG.svg"/>{{end}}</span>{{end}}
        {{if .Type}}<span class="property-type color-dark-light pres__font-11">{{.Type}}</span>{{end}}
      </div>
      <a class="property-title pres__title" href="{{.DetailURL}}" {{if .OpenExternal}}rel="nofollow" target="_blank"{{end}} title="{{.Title}}">{{.DisplayTitle}}</a>
      {{if .Breadcrumb}}<div class="property-info text-dark property-breadcrumb"><span class="property-breadcrumb-icon"><img alt="" aria-hidden="true" src="/static/img/location-marker-icon-2.svg"/></span><ul class="ellipsis color-dark">{{range .Breadcrumb}}<li><span class="line-ellipsis">{{.}}</span></li>{{end}}</ul></div>{{end}}
      <div class="reviews pres__rating-review">
        {{if .HasReviewScore}}<span class="review-score-badge {{.ReviewLikeState}}"><img alt="" aria-hidden="true" class="pres__icon" src="/static/img/thumbSVG.svg"/><span>{{.ReviewScore}}</span></span>{{else if eq .ReviewCount 0}}<span class="review-score-badge no-review">New</span>{{end}}
        {{if gt .ReviewCount 0}}<span class="number-of-review">{{.ReviewCountLabel}}</span>{{end}}
      </div>
      {{if .Attributes}}<div class="property-attributes">{{range .Attributes}}<span class="property-attribute">{{.}}</span>{{end}}</div>{{end}}
      {{if .Amenities}}<ul class="ellipsis color-dark pres__amenities">{{range $index, $amenity := .Amenities}}{{if lt $index 2}}<li>{{if $amenity.IconURL}}<img alt="" aria-hidden="true" src="{{$amenity.IconURL}}"/>{{end}}<span title="{{$amenity.Name}}">{{$amenity.DisplayName}}</span></li>{{end}}{{end}}{{if gt (len .Amenities) 2}}<li class="amenity-more" title="More amenities available" aria-label="More amenities available">...</li>{{end}}</ul>{{end}}
      <div class="tile-footer">
        {{if .NightlyPrice}}
        <div class="tile-price">
          <div class="tile-price-per-night"><span class="tile-price-value">{{.NightlyPrice}}</span><span class="tile-price-unit">/night</span><img alt="" aria-hidden="true" class="tile-price-info" src="/static/img/info.svg"/></div>
          {{if .SevenNightPrice}}<div class="tile-price-total">{{.StayNights}} nights - {{.SevenNightPrice}}</div>{{end}}
        </div>
        {{end}}
        <div class="tile-booking">
          {{if .PartnerKey}}<span class="overflow-hidden no-underline pres__responsive-image" title="{{.PartnerName}}">{{if eq .PartnerKey "booking"}}<img alt="Booking.com" class="partner-logo partner-logo--booking" loading="lazy" src="/images/booking.webp"/>{{else}}<span class="partner-logo partner-logo--{{.PartnerKey}}">{{.PartnerName}}</span>{{end}}</span>{{end}}
          <div class="pres__price"><a href="{{.URL}}" rel="nofollow" target="_blank">View Deal</a></div>
        </div>
      </div>
    </div>
  </div>
</div>
{{end}}
