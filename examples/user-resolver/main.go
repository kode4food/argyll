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

type UserInfo struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Email           string  `json:"email"`
	AccountType     string  `json:"account_type"`
	CreditLimit     float64 `json:"credit_limit"`
	MemberSince     string  `json:"member_since"`
	PreferredMethod string  `json:"preferred_method"`
}

// Simulated user database
var userDatabase = map[string]UserInfo{
	"user-123": {
		ID:              "user-123",
		Name:            "Alice Johnson",
		Email:           "alice@example.com",
		AccountType:     "premium",
		CreditLimit:     5000.00,
		MemberSince:     "2020-01-15",
		PreferredMethod: "email",
	},
	"user-456": {
		ID:              "user-456",
		Name:            "Bob Smith",
		Email:           "bob@example.com",
		AccountType:     "standard",
		CreditLimit:     1000.00,
		MemberSince:     "2023-06-01",
		PreferredMethod: "sms",
	},
	"user-789": {
		ID:              "user-789",
		Name:            "Carol Williams",
		Email:           "carol@example.com",
		AccountType:     "premium",
		CreditLimit:     10000.00,
		MemberSince:     "2019-03-20",
		PreferredMethod: "webhook",
	},
}

const version = "dev"

//go:embed user_info.schema.json
var userInfoSchema string

func main() {
	argyllURL := argyll.EnvOr(argyll.EnvLookup{
		Name:    "ARGYLL_URL",
		Default: argyll.DefaultURL,
	})

	logger := log.New("user-resolver-example", os.Getenv("ENV"), version)
	slog.SetDefault(logger)

	client := argyll.NewClient(argyllURL, 30*time.Second)

	err := client.RegisterSchema(context.Background(), &api.Schema{
		Name:   "user_info",
		Schema: json.RawMessage(userInfoSchema),
	})
	if err != nil {
		slog.Error("Failed to register user_info schema", log.Error(err))
		os.Exit(1)
	}

	err = client.NewStep().WithName("User Resolver").
		WithDescription("resolve user profile by user_id").
		WithTags(
			"domain:users", "capability:lookup", "example", "demo:checkout",
		).
		Optional("user_id", `"user-123"`).
		Output("user_info").
		Start(handle)

	if err != nil {
		slog.Error("Failed to setup user resolver", log.Error(err))
		os.Exit(1)
	}
}

func handle(_ argyll.StepContext, args api.Args) (api.Args, error) {
	time.Sleep(time.Duration(5+rand.Intn(5)) * time.Second)

	userID, hasUserID := args["user_id"].(string)
	if !hasUserID || userID == "" {
		// Default to first user if no ID provided
		userID = "user-123"
		slog.Info("No user_id provided, using default", slog.String("user_id", userID))
	}

	userInfo, ok := userDatabase[userID]
	if !ok {
		slog.Warn("User not found", slog.String("user_id", userID))
		return nil, argyll.NotFound("user not found: %s", userID)
	}

	slog.Info("User resolved successfully",
		slog.String("user_id", userInfo.ID),
		slog.String("name", userInfo.Name),
		slog.String("account_type", userInfo.AccountType))

	return api.Args{"user_info": userInfo}, nil
}
