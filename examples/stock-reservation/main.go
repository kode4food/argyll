package main

import (
	"fmt"
	"log/slog"
	"math/rand"
	"slices"
	"sync"
	"time"

	"github.com/argyll-systems/argyll/engine/pkg/api"
	argyll "github.com/argyll-systems/argyll/sdk/go"
)

type (
	// Order identifies the product and quantity being reserved
	Order struct {
		ID        string `json:"id"`
		ProductID string `json:"product_id"`
		Quantity  int    `json:"quantity"`
	}

	// StockReservation records a quantity of a product held for an order
	StockReservation struct {
		ReservationID string `json:"reservation_id"`
		OrderID       string `json:"order_id"`
		ProductID     string `json:"product_id"`
		Quantity      int    `json:"quantity"`
		Status        string `json:"status"`
		ReservedAt    string `json:"reserved_at"`
		ExpiresAt     string `json:"expires_at"`
	}

	// inventory simulates a database of stock levels and active reservations
	inventory struct {
		mu           sync.Mutex
		stockLevels  map[string]int
		reservations map[string][]StockReservation
		completed    map[api.Token]StockReservation
	}
)

var inv = newInventory()

//go:generate go tool argyll-gen -server .

func newInventory() *inventory {
	return &inventory{
		stockLevels: map[string]int{
			"prod-laptop":     50,
			"prod-mouse":      200,
			"prod-keyboard":   75,
			"prod-monitor":    30,
			"prod-headphones": 0,
		},
		reservations: map[string][]StockReservation{},
		completed:    map[api.Token]StockReservation{},
	}
}

//argyll:wrap stock-reservation;name:Stock Reservation
//argyll:compensate releaseStock
//argyll:description reserve inventory for an order
//argyll:tags domain:inventory; capability:reserve; example; demo:checkout
func reserveStock(ctx argyll.StepContext, order Order) (reservation StockReservation, err error) {
	tkn, ok := ctx.Metadata().GetString[api.Token](api.MetaWorkToken)
	if !ok {
		return StockReservation{}, argyll.BadRequest("work token required")
	}
	inv.mu.Lock()
	out, ok := inv.completed[tkn]
	inv.mu.Unlock()
	if ok {
		return out, nil
	}

	orderID := order.ID
	productID := order.ProductID
	quantity := order.Quantity

	slog.Info("Attempting stock reservation",
		slog.String("order_id", orderID),
		slog.String("product_id", productID),
		slog.Int("quantity", quantity))

	simulateLatency()

	inv.mu.Lock()
	defer inv.mu.Unlock()
	if out, ok := inv.completed[tkn]; ok {
		return out, nil
	}

	currentStock, ok := inv.stockLevels[productID]
	if !ok {
		slog.Warn("Product not found in stock system", slog.String("product_id", productID))
		return StockReservation{}, argyll.NotFound(
			"product %s not found in stock system", productID,
		)
	}

	if currentStock < quantity {
		slog.Warn("Insufficient stock for reservation",
			slog.String("product_id", productID),
			slog.Int("requested", quantity),
			slog.Int("available", currentStock))
		return StockReservation{}, argyll.Conflict(
			"insufficient stock: requested %d, available %d", quantity, currentStock,
		)
	}

	// Reserve the stock
	inv.stockLevels[productID] = currentStock - quantity

	reservation = StockReservation{
		ReservationID: fmt.Sprintf("RES-%d", time.Now().UnixNano()),
		OrderID:       orderID,
		ProductID:     productID,
		Quantity:      quantity,
		Status:        "reserved",
		ReservedAt:    time.Now().Format(time.RFC3339),
		ExpiresAt:     time.Now().Add(30 * time.Minute).Format(time.RFC3339),
	}

	// Track reservation
	inv.reservations[productID] = append(inv.reservations[productID], reservation)
	inv.completed[tkn] = reservation

	slog.Info("Stock reserved",
		slog.String("reservation_id", reservation.ReservationID),
		slog.String("product_id", productID),
		slog.Int("quantity", quantity),
		slog.Int("stock_before", currentStock),
		slog.Int("stock_after", inv.stockLevels[productID]))

	return reservation, nil
}

func releaseStock(reservation StockReservation) error {
	reservationID := reservation.ReservationID
	productID := reservation.ProductID

	slog.Info("Attempting stock release",
		slog.String("reservation_id", reservationID),
		slog.String("product_id", productID))

	inv.mu.Lock()

	// Releasing an unknown reservation is a no-op, so a repeated compensation cannot return the
	// same stock twice
	held := inv.reservations[productID]
	idx := slices.IndexFunc(held, func(r StockReservation) bool {
		return r.ReservationID == reservationID
	})
	if idx < 0 {
		inv.mu.Unlock()
		slog.Info("Reservation already released",
			slog.String("reservation_id", reservationID),
			slog.String("product_id", productID))
		return nil
	}

	quantity := held[idx].Quantity
	before := inv.stockLevels[productID]
	after := before + quantity
	inv.stockLevels[productID] = after
	inv.reservations[productID] = slices.Delete(held, idx, idx+1)
	inv.mu.Unlock()

	simulateLatency()

	slog.Info("Stock released",
		slog.String("reservation_id", reservationID),
		slog.String("product_id", productID),
		slog.Int("quantity", quantity),
		slog.Int("stock_before", before),
		slog.Int("stock_after", after))

	return nil
}

func simulateLatency() {
	time.Sleep(time.Duration(5+rand.Intn(5)) * time.Second)
}
