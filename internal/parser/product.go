package parser

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type ProductData struct {
	Title        string  `json:"title,omitempty"`
	Price        float64 `json:"price,omitempty"`
	Currency     string  `json:"currency,omitempty"`
	Availability string  `json:"availability,omitempty"`
	Image        string  `json:"image,omitempty"`
	SKU          string  `json:"sku,omitempty"`
}

// ExtractProduct parses HTML content and returns structured e-commerce data.
func ExtractProduct(htmlContent string) (*ProductData, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		return nil, fmt.Errorf("failed to parse HTML: %w", err)
	}

	product := &ProductData{}

	// 1. Try extracting from Schema.org / JSON-LD scripts
	doc.Find("script[type='application/ld+json']").Each(func(_ int, s *goquery.Selection) {
		text := strings.TrimSpace(s.Text())
		if text == "" {
			return
		}

		var rawData interface{}
		if err := json.Unmarshal([]byte(text), &rawData); err != nil {
			return
		}

		parseJSONLDNode(rawData, product)
	})

	// 2. Fallback to OpenGraph meta tags if JSON-LD missed anything
	if product.Title == "" {
		product.Title, _ = doc.Find("meta[property='og:title']").Attr("content")
	}
	if product.Image == "" {
		product.Image, _ = doc.Find("meta[property='og:image']").Attr("content")
	}
	if product.Price == 0 {
		priceStr, _ := doc.Find("meta[property='og:price:amount']").Attr("content")
		if priceStr != "" {
			product.Price, _ = strconv.ParseFloat(priceStr, 64)
		}
	}
	if product.Currency == "" {
		product.Currency, _ = doc.Find("meta[property='og:price:currency']").Attr("content")
	}

	return product, nil
}

func parseJSONLDNode(data interface{}, p *ProductData) {
	switch v := data.(type) {
	case map[string]interface{}:
		typeVal, _ := v["@type"].(string)
		if strings.EqualFold(typeVal, "Product") {
			extractFromMap(v, p)
		}
		for _, child := range v {
			parseJSONLDNode(child, p)
		}
	case []interface{}:
		for _, item := range v {
			parseJSONLDNode(item, p)
		}
	}
}

func extractFromMap(m map[string]interface{}, p *ProductData) {
	if title, ok := m["name"].(string); ok && p.Title == "" {
		p.Title = title
	}
	if sku, ok := m["sku"].(string); ok && p.SKU == "" {
		p.SKU = sku
	}
	if img, ok := m["image"].(string); ok && p.Image == "" {
		p.Image = img
	}

	// Parse Offers for Price & Currency
	if offers, ok := m["offers"].(map[string]interface{}); ok {
		extractOfferDetails(offers, p)
	} else if offersList, ok := m["offers"].([]interface{}); ok && len(offersList) > 0 {
		if firstOffer, ok := offersList[0].(map[string]interface{}); ok {
			extractOfferDetails(firstOffer, p)
		}
	}
}

func extractOfferDetails(offer map[string]interface{}, p *ProductData) {
	if curr, ok := offer["priceCurrency"].(string); ok && p.Currency == "" {
		p.Currency = curr
	}
	if avail, ok := offer["availability"].(string); ok && p.Availability == "" {
		p.Availability = avail
	}

	if priceVal, ok := offer["price"]; ok && p.Price == 0 {
		switch v := priceVal.(type) {
		case string:
			cleanPrice := regexp.MustCompile(`[^0-9.]`).ReplaceAllString(v, "")
			p.Price, _ = strconv.ParseFloat(cleanPrice, 64)
		case float64:
			p.Price = v
		}
	}
}
