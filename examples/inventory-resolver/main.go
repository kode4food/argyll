package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"log/slog"
	"math/rand"
	"os"
	"time"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	"github.com/argyll-systems/argyll/engine/pkg/log"
	argyll "github.com/argyll-systems/argyll/sdk/go"
)

type ProductInfo struct {
	ProductID       string  `json:"product_id"`
	Name            string  `json:"name"`
	Price           float64 `json:"price"`
	AvailableStock  int     `json:"available_stock"`
	ReservedStock   int     `json:"reserved_stock"`
	MinimumOrderQty int     `json:"minimum_order_qty"`
	MaximumOrderQty int     `json:"maximum_order_qty"`
	Category        string  `json:"category"`
	ShippingWeight  float64 `json:"shipping_weight_kg"`
}

// Simulated inventory database with mutex for thread-safe access
var inventoryDB = map[string]ProductInfo{
	"prod-laptop": {
		ProductID:       "prod-laptop",
		Name:            "Professional Laptop",
		Price:           1299.99,
		AvailableStock:  50,
		ReservedStock:   5,
		MinimumOrderQty: 1,
		MaximumOrderQty: 10,
		Category:        "electronics",
		ShippingWeight:  2.5,
	},
	"prod-mouse": {
		ProductID:       "prod-mouse",
		Name:            "Wireless Mouse",
		Price:           29.99,
		AvailableStock:  200,
		ReservedStock:   10,
		MinimumOrderQty: 1,
		MaximumOrderQty: 50,
		Category:        "accessories",
		ShippingWeight:  0.2,
	},
	"prod-keyboard": {
		ProductID:       "prod-keyboard",
		Name:            "Mechanical Keyboard",
		Price:           149.99,
		AvailableStock:  75,
		ReservedStock:   8,
		MinimumOrderQty: 1,
		MaximumOrderQty: 25,
		Category:        "accessories",
		ShippingWeight:  1.2,
	},
	"prod-monitor": {
		ProductID:       "prod-monitor",
		Name:            `4K Monitor 27"`,
		Price:           449.99,
		AvailableStock:  30,
		ReservedStock:   3,
		MinimumOrderQty: 1,
		MaximumOrderQty: 5,
		Category:        "electronics",
		ShippingWeight:  6.5,
	},
	"prod-headphones": {
		ProductID:       "prod-headphones",
		Name:            "Noise-Canceling Headphones",
		Price:           249.99,
		AvailableStock:  0, // Out of stock
		ReservedStock:   0,
		MinimumOrderQty: 1,
		MaximumOrderQty: 10,
		Category:        "accessories",
		ShippingWeight:  0.4,
	},
}

const version = "dev"

//go:embed product_info.schema.json
var productInfoSchema string

func main() {
	argyllURL := argyll.EnvOr(argyll.EnvLookup{
		Name:    "ARGYLL_URL",
		Default: argyll.DefaultURL,
	})

	logger := log.New("inventory-resolver-example", os.Getenv("ENV"), version)
	slog.SetDefault(logger)

	client := argyll.NewClient(argyllURL, 30*time.Second)

	err := client.RegisterSchema(context.Background(), &api.Schema{
		Name:   "product_info",
		Schema: json.RawMessage(productInfoSchema),
	})
	if err != nil {
		slog.Error("Failed to register product_info schema", log.Error(err))
		os.Exit(1)
	}

	err = client.NewStep().WithName("Inventory Resolver").
		WithDescription(
			"resolve product inventory details by product_id",
		).
		WithTags(
			"domain:inventory", "capability:lookup", "example", "demo:checkout",
		).
		Optional("product_id", `"prod-laptop"`).
		Output("product_info").
		Start(handle)

	if err != nil {
		slog.Error("Failed to setup inventory resolver", log.Error(err))
		os.Exit(1)
	}
}

func handle(_ argyll.StepContext, args api.Args) (api.Args, error) {
	time.Sleep(time.Duration(5+rand.Intn(5)) * time.Second)

	productID, hasProductID := args["product_id"].(string)
	if !hasProductID || productID == "" {
		// Default to laptop if no product specified
		productID = "prod-laptop"
		slog.Info("No product_id provided, using default", slog.String("product_id", productID))
	}

	productInfo, ok := inventoryDB[productID]

	if !ok {
		slog.Warn("Product not found in inventory", slog.String("product_id", productID))
		return nil, argyll.NotFound("product not found: %s", productID)
	}

	slog.Info("Product inventory resolved",
		slog.String("product_id", productInfo.ProductID),
		slog.String("name", productInfo.Name),
		slog.Int("available_stock", productInfo.AvailableStock),
		slog.Float64("price", productInfo.Price))

	return api.Args{"product_info": productInfo}, nil
}
