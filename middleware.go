package main

import (
	"net/http"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
)

// RequireActiveSubscription is middleware that checks if the user has an active subscription
func RequireActiveSubscription(app *pocketbase.PocketBase) func(e *core.RequestEvent) error {
	return func(e *core.RequestEvent) error {
		info, err := e.RequestInfo()
		if err != nil || info.Auth == nil {
			return e.JSON(http.StatusUnauthorized, map[string]string{
				"error": "authentication required",
			})
		}

		status := info.Auth.GetString("subscription_status")
		if status != "active" && status != "trialing" {
			return e.JSON(http.StatusForbidden, map[string]string{
				"error":  "active subscription required",
				"status": status,
			})
		}

		return e.Next()
	}
}

// RequireSubscriptionStatus is middleware that checks for specific subscription statuses
func RequireSubscriptionStatus(app *pocketbase.PocketBase, allowedStatuses ...string) func(e *core.RequestEvent) error {
	statusMap := make(map[string]bool)
	for _, s := range allowedStatuses {
		statusMap[s] = true
	}

	return func(e *core.RequestEvent) error {
		info, err := e.RequestInfo()
		if err != nil || info.Auth == nil {
			return e.JSON(http.StatusUnauthorized, map[string]string{
				"error": "authentication required",
			})
		}

		status := info.Auth.GetString("subscription_status")
		if !statusMap[status] {
			return e.JSON(http.StatusForbidden, map[string]string{
				"error":           "subscription status not allowed",
				"current_status":  status,
			})
		}

		return e.Next()
	}
}

// GetUserSubscription is a helper to get the user's current subscription
func GetUserSubscription(app *pocketbase.PocketBase, userId string) (*core.Record, error) {
	usersCollection, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return nil, err
	}

	user, err := app.FindRecordById(usersCollection, userId)
	if err != nil {
		return nil, err
	}

	stripeCustomerId := user.GetString("stripe_customer_id")
	if stripeCustomerId == "" {
		return nil, nil
	}

	subscriptionsCollection, err := app.FindCollectionByNameOrId("subscriptions")
	if err != nil {
		return nil, err
	}

	records, err := app.FindRecordsByFilter(
		subscriptionsCollection,
		"stripe_customer_id = {:customerId} && status = 'active'",
		"-created",
		1,
		0,
		map[string]any{"customerId": stripeCustomerId},
	)

	if err != nil || len(records) == 0 {
		return nil, nil
	}

	return records[0], nil
}

// IsSubscribed checks if a user has an active subscription
func IsSubscribed(app *pocketbase.PocketBase, userId string) bool {
	subscription, err := GetUserSubscription(app, userId)
	return err == nil && subscription != nil
}
