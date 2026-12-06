package controller

import (
	"backend/db"
	"backend/models"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

func getSiteBaseURL() string {
	base := strings.TrimSpace(os.Getenv("FRONTEND_URL"))
	if base == "" || strings.Contains(base, "localhost") {
		return "https://kadaitheru.com"
	}
	return strings.TrimRight(base, "/")
}

// GetDynamicSitemap serves a live XML sitemap containing platform pages, public stores, and products.
func GetDynamicSitemap(c fiber.Ctx) error {
	baseURL := getSiteBaseURL()
	today := time.Now().UTC().Format("2006-01-02")

	var stores []models.Store
	if err := db.DB.
		Where("is_suspended = ? AND is_active = ?", false, true).
		Preload("Products", func(tx *gorm.DB) *gorm.DB {
			return tx.Where("is_active = ?", true)
		}).
		Order("updated_at desc").
		Find(&stores).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("Could not generate sitemap")
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")

	appendURL := func(loc, lastmod, changefreq, priority string) {
		b.WriteString("  <url>\n")
		b.WriteString(fmt.Sprintf("    <loc>%s</loc>\n", html.EscapeString(loc)))
		if lastmod != "" {
			b.WriteString(fmt.Sprintf("    <lastmod>%s</lastmod>\n", html.EscapeString(lastmod)))
		}
		b.WriteString(fmt.Sprintf("    <changefreq>%s</changefreq>\n", changefreq))
		b.WriteString(fmt.Sprintf("    <priority>%s</priority>\n", priority))
		b.WriteString("  </url>\n")
	}

	appendURL(baseURL+"/", today, "daily", "1.0")
	appendURL(baseURL+"/demo/basic", today, "weekly", "0.7")
	appendURL(baseURL+"/demo/growth", today, "weekly", "0.7")
	appendURL(baseURL+"/privacy-policy", today, "yearly", "0.3")
	appendURL(baseURL+"/terms", today, "yearly", "0.3")

	for _, s := range stores {
		if strings.TrimSpace(s.Slug) == "" {
			continue
		}
		storeMod := s.UpdatedAt.UTC().Format("2006-01-02")
		if storeMod == "0001-01-01" {
			storeMod = today
		}
		appendURL(fmt.Sprintf("%s/store/%s", baseURL, s.Slug), storeMod, "daily", "0.9")
		appendURL(fmt.Sprintf("%s/order/%s", baseURL, s.Slug), storeMod, "daily", "0.8")

		for _, p := range s.Products {
			prodMod := p.UpdatedAt.UTC().Format("2006-01-02")
			if prodMod == "0001-01-01" {
				prodMod = storeMod
			}
			appendURL(fmt.Sprintf("%s/store/%s/p/%s", baseURL, s.Slug, p.ID.String()), prodMod, "weekly", "0.8")
		}
	}

	b.WriteString("</urlset>\n")
	c.Set("Content-Type", "application/xml; charset=utf-8")
	c.Set("Cache-Control", "public, max-age=900")
	return c.SendString(b.String())
}

// GetLlmsTxt serves a structured Markdown summary for AI search engines (ChatGPT, Perplexity, Gemini, Claude).
func GetLlmsTxt(c fiber.Ctx) error {
	baseURL := getSiteBaseURL()

	var stores []models.Store
	db.DB.
		Where("is_suspended = ? AND is_active = ?", false, true).
		Preload("SEO").
		Preload("Products", func(tx *gorm.DB) *gorm.DB {
			return tx.Where("is_active = ?", true)
		}).
		Order("updated_at desc").
		Limit(50).
		Find(&stores)

	var b strings.Builder
	b.WriteString("# Kadaitheru\n\n")
	b.WriteString("> Kadaitheru (https://kadaitheru.com) is a zero-commission online store builder, order management system (OMS), WhatsApp commerce platform, and direct UPI billing solution built for small businesses, retail shops, boutiques, home bakers, and D2C sellers in India.\n\n")

	b.WriteString("## Core Services & Capabilities\n")
	b.WriteString("- **Online Storefront & Digital Catalog Builder**: Launch mobile-first web stores (`Basic` minimal or `Growth` D2C flagship templates) with custom brand colors, categories, search, SEO tools, and product variations.\n")
	b.WriteString("- **Order Management System (OMS)**: Real-time order dashboard, status tracking (`Pending Payment`, `Confirmed`, `Preparing`, `Ready`, `Delivered`, `Cancelled`), bulk confirmed order printing, public order tracking (`/track/{orderNumber}`), and thermal/A4 receipt generation.\n")
	b.WriteString("- **15-Second Quick Order Link**: Single-page checkout link (`/order/{slug}`) optimized for Instagram bios and WhatsApp sharing.\n")
	b.WriteString("- **Direct UPI Billing & Cash on Delivery (COD)**: 0% platform commission — payments go straight to the merchant's bank account via GPay, PhonePe, Paytm, BHIM UPI QR, or COD.\n")
	b.WriteString("- **WhatsApp Commerce**: One-click WhatsApp order confirmation and direct customer enquiry links.\n")
	b.WriteString("- **Pricing**: 100% Free Early Access (₹0 subscription fees, 0% platform commission, unlimited products and orders).\n\n")

	b.WriteString("## Businesses & Industries Served\n")
	b.WriteString("Boutiques & Saree Sellers, Home Bakers & Sweet Shops, Kirana & Grocery Supermarkets, Imitation & Bridal Jewellery Stores, Mobile & Electronics Shops, Gift & Craft Creators, and Local D2C Brands in India.\n\n")

	b.WriteString("## Important Platform URLs\n")
	b.WriteString(fmt.Sprintf("- [Kadaitheru Homepage](%s/)\n", baseURL))
	b.WriteString(fmt.Sprintf("- [Basic Store Demo](%s/demo/basic)\n", baseURL))
	b.WriteString(fmt.Sprintf("- [Growth Store Demo](%s/demo/growth)\n", baseURL))
	b.WriteString(fmt.Sprintf("- [XML Sitemap](%s/sitemap.xml)\n\n", baseURL))

	if len(stores) > 0 {
		b.WriteString("## Active Public Storefronts on Kadaitheru\n")
		for _, s := range stores {
			if strings.TrimSpace(s.Slug) == "" {
				continue
			}
			desc := strings.TrimSpace(s.Description)
			if desc == "" {
				desc = strings.TrimSpace(s.SEO.Description)
			}
			if desc == "" {
				desc = fmt.Sprintf("Online store with %d products and direct UPI / WhatsApp ordering.", len(s.Products))
			}
			if len(desc) > 160 {
				desc = desc[:157] + "..."
			}
			line := fmt.Sprintf("- [%s](%s/store/%s): %s", s.Name, baseURL, s.Slug, desc)
			if strings.TrimSpace(s.SEO.Keywords) != "" {
				line += fmt.Sprintf(" (Keywords: %s)", strings.TrimSpace(s.SEO.Keywords))
			}
			b.WriteString(line + "\n")
		}
	}

	c.Set("Content-Type", "text/plain; charset=utf-8")
	c.Set("Cache-Control", "public, max-age=900")
	return c.SendString(b.String())
}

// GetStoreCrawlerHTML renders rich metadata, JSON-LD, and semantic product HTML for search & AI bots.
func GetStoreCrawlerHTML(c fiber.Ctx) error {
	baseURL := getSiteBaseURL()
	slug := strings.TrimSpace(c.Params("slug"))
	productID := strings.TrimSpace(c.Params("productId"))
	isQuickOrder := strings.Contains(c.Path(), "/seo/order/")

	var store models.Store
	if err := db.DB.
		Preload("Address").
		Preload("SEO").
		Preload("Products", func(tx *gorm.DB) *gorm.DB {
			return tx.Where("is_active = ?", true)
		}).
		Where("slug = ? AND is_suspended = ?", slug, false).
		First(&store).Error; err != nil {
		c.Set("Content-Type", "text/html; charset=utf-8")
		return c.Status(fiber.StatusNotFound).SendString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="robots" content="noindex, nofollow"><title>Store Not Found | Kadaitheru</title></head><body><h1>Store Not Found</h1></body></html>`)
	}

	var activeProduct *models.Product
	if productID != "" {
		for i := range store.Products {
			if store.Products[i].ID.String() == productID {
				activeProduct = &store.Products[i]
				break
			}
		}
	}

	canonicalURL := fmt.Sprintf("%s/store/%s", baseURL, store.Slug)
	if isQuickOrder {
		canonicalURL = fmt.Sprintf("%s/order/%s", baseURL, store.Slug)
	} else if activeProduct != nil {
		canonicalURL = fmt.Sprintf("%s/store/%s/p/%s", baseURL, store.Slug, activeProduct.ID.String())
	}

	title := strings.TrimSpace(store.SEO.Title)
	if title == "" {
		title = store.Name + " — Online Store"
	}
	if isQuickOrder {
		title = "Quick Order from " + store.Name
	} else if activeProduct != nil {
		title = fmt.Sprintf("%s — %s", activeProduct.Name, store.Name)
	}

	description := strings.TrimSpace(store.SEO.Description)
	if description == "" {
		description = strings.TrimSpace(store.Description)
	}
	if description == "" {
		description = fmt.Sprintf("Shop online from %s on Kadaitheru. Order directly via UPI, Cash on Delivery, or WhatsApp.", store.Name)
	}
	if activeProduct != nil && strings.TrimSpace(activeProduct.Description) != "" {
		description = strings.TrimSpace(activeProduct.Description)
	}

	keywords := strings.TrimSpace(store.SEO.Keywords)
	if keywords == "" {
		keywords = fmt.Sprintf("%s, online store, whatsapp order, upi checkout, kadaitheru", store.Name)
	}

	imageURL := baseURL + "/logo.png"
	if activeProduct != nil && len(activeProduct.Images) > 0 && activeProduct.Images[0] != "" {
		imageURL = activeProduct.Images[0]
	} else if len(store.SEO.OgImageUrl) > 0 && store.SEO.OgImageUrl[0] != "" {
		imageURL = store.SEO.OgImageUrl[0]
	} else if len(store.BannerImages) > 0 && store.BannerImages[0] != "" {
		imageURL = store.BannerImages[0]
	} else if len(store.Logo) > 0 && store.Logo[0] != "" {
		imageURL = store.Logo[0]
	}

	addressStr := strings.TrimSpace(store.MapLink)
	if len(store.Address) > 0 {
		a := store.Address[0]
		parts := []string{}
		for _, part := range []string{a.Street, a.City, a.State, a.Country, a.PostalCode} {
			if strings.TrimSpace(part) != "" {
				parts = append(parts, strings.TrimSpace(part))
			}
		}
		if len(parts) > 0 {
			addressStr = strings.Join(parts, ", ")
		}
	}

	// Build JSON-LD schema
	schemaObj := map[string]any{
		"@context":    "https://schema.org",
		"@type":       "Store",
		"name":        store.Name,
		"url":         canonicalURL,
		"image":       imageURL,
		"description": description,
	}
	if addressStr != "" {
		schemaObj["address"] = map[string]any{
			"@type":         "PostalAddress",
			"streetAddress": addressStr,
		}
	}
	if activeProduct != nil {
		effectivePrice := activeProduct.Price
		if activeProduct.OfferPrice > 0 && activeProduct.OfferPrice < activeProduct.Price {
			effectivePrice = activeProduct.OfferPrice
		}
		availability := "https://schema.org/InStock"
		if activeProduct.OutOfStock {
			availability = "https://schema.org/OutOfStock"
		}
		schemaObj = map[string]any{
			"@context":    "https://schema.org",
			"@type":       "Product",
			"name":        activeProduct.Name,
			"image":       imageURL,
			"description": description,
			"sku":         activeProduct.ID.String(),
			"brand": map[string]any{
				"@type": "Brand",
				"name":  store.Name,
			},
			"offers": map[string]any{
				"@type":         "Offer",
				"url":           canonicalURL,
				"priceCurrency": "INR",
				"price":         effectivePrice,
				"availability":  availability,
				"itemCondition": "https://schema.org/NewCondition",
			},
		}
	}
	schemaBytes, _ := json.Marshal(schemaObj)

	var productsHTML strings.Builder
	for _, p := range store.Products {
		price := p.Price
		if p.OfferPrice > 0 && p.OfferPrice < p.Price {
			price = p.OfferPrice
		}
		prodURL := fmt.Sprintf("%s/store/%s/p/%s", baseURL, store.Slug, p.ID.String())
		productsHTML.WriteString(fmt.Sprintf(
			`<article><h2><a href="%s">%s</a></h2><p>%s</p><p>Price: ₹%d</p></article>`+"\n",
			html.EscapeString(prodURL),
			html.EscapeString(p.Name),
			html.EscapeString(p.Description),
			price,
		))
	}

	ogType := "website"
	if activeProduct != nil {
		ogType = "product"
	}

	pageHTML := fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>%s | Kadaitheru</title>
  <meta name="description" content="%s" />
  <meta name="keywords" content="%s" />
  <meta name="robots" content="index, follow" />
  <link rel="canonical" href="%s" />
  <meta property="og:type" content="%s" />
  <meta property="og:site_name" content="Kadaitheru" />
  <meta property="og:url" content="%s" />
  <meta property="og:title" content="%s | Kadaitheru" />
  <meta property="og:description" content="%s" />
  <meta property="og:image" content="%s" />
  <meta name="twitter:card" content="summary_large_image" />
  <meta name="twitter:title" content="%s | Kadaitheru" />
  <meta name="twitter:description" content="%s" />
  <meta name="twitter:image" content="%s" />
  <script type="application/ld+json">%s</script>
</head>
<body>
  <header>
    <h1>%s</h1>
    <p>%s</p>
  </header>
  <main>
    %s
  </main>
  <footer>
    <p>Powered by <a href="%s/">Kadaitheru</a> — Free Online Store &amp; Order Management Platform</p>
  </footer>
</body>
</html>`,
		html.EscapeString(title),
		html.EscapeString(description),
		html.EscapeString(keywords),
		html.EscapeString(canonicalURL),
		ogType,
		html.EscapeString(canonicalURL),
		html.EscapeString(title),
		html.EscapeString(description),
		html.EscapeString(imageURL),
		html.EscapeString(title),
		html.EscapeString(description),
		html.EscapeString(imageURL),
		string(schemaBytes),
		html.EscapeString(store.Name),
		html.EscapeString(description),
		productsHTML.String(),
		html.EscapeString(baseURL),
	)

	c.Set("Content-Type", "text/html; charset=utf-8")
	c.Set("Cache-Control", "public, max-age=300")
	return c.SendString(pageHTML)
}
