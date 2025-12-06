package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
)

// StripeEvent represents a Stripe webhook event
type StripeEvent struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Data    json.RawMessage `json:"data"`
	Created int64           `json:"created"`
}

// StripeEventData represents the data object in a Stripe event
type StripeEventData struct {
	Object json.RawMessage `json:"object"`
}

// StripeSubscription represents a Stripe subscription object
type StripeSubscription struct {
	ID                 string `json:"id"`
	Customer           string `json:"customer"`
	Status             string `json:"status"`
	CurrentPeriodStart int64  `json:"current_period_start"`
	CurrentPeriodEnd   int64  `json:"current_period_end"`
	CancelAtPeriodEnd  bool   `json:"cancel_at_period_end"`
	Items              struct {
		Data []struct {
			Price struct {
				ID      string `json:"id"`
				Product string `json:"product"`
			} `json:"price"`
		} `json:"data"`
	} `json:"items"`
}

// StripeCheckoutSession represents a Stripe checkout session object
type StripeCheckoutSession struct {
	ID           string `json:"id"`
	Customer     string `json:"customer"`
	Subscription string `json:"subscription"`
	ClientReferenceID string `json:"client_reference_id"`
	CustomerEmail     string `json:"customer_email"`
}

// StripeInvoice represents a Stripe invoice object
type StripeInvoice struct {
	ID           string `json:"id"`
	Customer     string `json:"customer"`
	Subscription string `json:"subscription"`
	Status       string `json:"status"`
	AmountPaid   int64  `json:"amount_paid"`
	Currency     string `json:"currency"`
}

func main() {
	app := pocketbase.New()

	// Register Stripe webhook endpoint
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.POST("/api/stripe/webhook", func(e *core.RequestEvent) error {
			return handleStripeWebhook(app, e)
		})

		return se.Next()
	})

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}

// handleStripeWebhook processes incoming Stripe webhook events
func handleStripeWebhook(app *pocketbase.PocketBase, e *core.RequestEvent) error {
	payload, err := io.ReadAll(e.Request.Body)
	if err != nil {
		return e.JSON(http.StatusBadRequest, map[string]string{"error": "failed to read request body"})
	}

	// Verify webhook signature
	sigHeader := e.Request.Header.Get("Stripe-Signature")
	webhookSecret := os.Getenv("STRIPE_WEBHOOK_SECRET")

	if webhookSecret != "" && !verifyStripeSignature(payload, sigHeader, webhookSecret) {
		return e.JSON(http.StatusUnauthorized, map[string]string{"error": "invalid signature"})
	}

	var event StripeEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return e.JSON(http.StatusBadRequest, map[string]string{"error": "invalid event payload"})
	}

	var eventData StripeEventData
	if err := json.Unmarshal(event.Data, &eventData); err != nil {
		return e.JSON(http.StatusBadRequest, map[string]string{"error": "invalid event data"})
	}

	// Handle different event types
	switch event.Type {
	case "checkout.session.completed":
		var session StripeCheckoutSession
		if err := json.Unmarshal(eventData.Object, &session); err != nil {
			log.Printf("Error parsing checkout session: %v", err)
			return e.JSON(http.StatusBadRequest, map[string]string{"error": "invalid checkout session"})
		}
		if err := handleCheckoutCompleted(app, &session); err != nil {
			log.Printf("Error handling checkout completed: %v", err)
		}

	case "customer.subscription.created", "customer.subscription.updated":
		var subscription StripeSubscription
		if err := json.Unmarshal(eventData.Object, &subscription); err != nil {
			log.Printf("Error parsing subscription: %v", err)
			return e.JSON(http.StatusBadRequest, map[string]string{"error": "invalid subscription"})
		}
		if err := handleSubscriptionUpdated(app, &subscription); err != nil {
			log.Printf("Error handling subscription update: %v", err)
		}

	case "customer.subscription.deleted":
		var subscription StripeSubscription
		if err := json.Unmarshal(eventData.Object, &subscription); err != nil {
			log.Printf("Error parsing subscription: %v", err)
			return e.JSON(http.StatusBadRequest, map[string]string{"error": "invalid subscription"})
		}
		if err := handleSubscriptionDeleted(app, &subscription); err != nil {
			log.Printf("Error handling subscription deletion: %v", err)
		}

	case "invoice.paid":
		var invoice StripeInvoice
		if err := json.Unmarshal(eventData.Object, &invoice); err != nil {
			log.Printf("Error parsing invoice: %v", err)
			return e.JSON(http.StatusBadRequest, map[string]string{"error": "invalid invoice"})
		}
		if err := handleInvoicePaid(app, &invoice); err != nil {
			log.Printf("Error handling invoice paid: %v", err)
		}

	case "invoice.payment_failed":
		var invoice StripeInvoice
		if err := json.Unmarshal(eventData.Object, &invoice); err != nil {
			log.Printf("Error parsing invoice: %v", err)
			return e.JSON(http.StatusBadRequest, map[string]string{"error": "invalid invoice"})
		}
		if err := handleInvoicePaymentFailed(app, &invoice); err != nil {
			log.Printf("Error handling payment failed: %v", err)
		}
	}

	return e.JSON(http.StatusOK, map[string]string{"received": "true"})
}

// verifyStripeSignature verifies the Stripe webhook signature
func verifyStripeSignature(payload []byte, sigHeader, secret string) bool {
	if sigHeader == "" {
		return false
	}

	// Parse signature header
	var timestamp, signature string
	pairs := strings.Split(sigHeader, ",")
	for _, pair := range pairs {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "t":
			timestamp = kv[1]
		case "v1":
			signature = kv[1]
		}
	}

	if timestamp == "" || signature == "" {
		return false
	}

	// Compute expected signature
	signedPayload := timestamp + "." + string(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signedPayload))
	expectedSig := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(signature), []byte(expectedSig))
}

// handleCheckoutCompleted processes checkout.session.completed events
func handleCheckoutCompleted(app *pocketbase.PocketBase, session *StripeCheckoutSession) error {
	// Find user by client_reference_id (should be the PocketBase user ID)
	if session.ClientReferenceID == "" {
		log.Printf("No client_reference_id in checkout session %s", session.ID)
		return nil
	}

	usersCollection, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return err
	}

	user, err := app.FindRecordById(usersCollection, session.ClientReferenceID)
	if err != nil {
		log.Printf("User not found for client_reference_id %s: %v", session.ClientReferenceID, err)
		return err
	}

	// Update user with Stripe customer ID
	user.Set("stripe_customer_id", session.Customer)
	if err := app.Save(user); err != nil {
		return err
	}

	log.Printf("Updated user %s with Stripe customer %s", user.Id, session.Customer)
	return nil
}

// handleSubscriptionUpdated processes subscription created/updated events
func handleSubscriptionUpdated(app *pocketbase.PocketBase, subscription *StripeSubscription) error {
	subscriptionsCollection, err := app.FindCollectionByNameOrId("subscriptions")
	if err != nil {
		return err
	}

	// Try to find existing subscription
	records, err := app.FindRecordsByFilter(
		subscriptionsCollection,
		"stripe_subscription_id = {:subId}",
		"-created",
		1,
		0,
		map[string]any{"subId": subscription.ID},
	)

	var record *core.Record
	if err != nil || len(records) == 0 {
		// Create new subscription record
		record = core.NewRecord(subscriptionsCollection)
		record.Set("stripe_subscription_id", subscription.ID)
	} else {
		record = records[0]
	}

	// Update subscription fields
	record.Set("stripe_customer_id", subscription.Customer)
	record.Set("status", subscription.Status)
	record.Set("current_period_start", time.Unix(subscription.CurrentPeriodStart, 0))
	record.Set("current_period_end", time.Unix(subscription.CurrentPeriodEnd, 0))
	record.Set("cancel_at_period_end", subscription.CancelAtPeriodEnd)

	if len(subscription.Items.Data) > 0 {
		record.Set("stripe_price_id", subscription.Items.Data[0].Price.ID)
		record.Set("stripe_product_id", subscription.Items.Data[0].Price.Product)
	}

	if err := app.Save(record); err != nil {
		return err
	}

	// Also update the user's subscription status
	if err := updateUserSubscriptionStatus(app, subscription.Customer, subscription.Status); err != nil {
		log.Printf("Failed to update user subscription status: %v", err)
	}

	log.Printf("Subscription %s updated: status=%s", subscription.ID, subscription.Status)
	return nil
}

// handleSubscriptionDeleted processes subscription deleted events
func handleSubscriptionDeleted(app *pocketbase.PocketBase, subscription *StripeSubscription) error {
	subscriptionsCollection, err := app.FindCollectionByNameOrId("subscriptions")
	if err != nil {
		return err
	}

	records, err := app.FindRecordsByFilter(
		subscriptionsCollection,
		"stripe_subscription_id = {:subId}",
		"-created",
		1,
		0,
		map[string]any{"subId": subscription.ID},
	)

	if err != nil || len(records) == 0 {
		log.Printf("Subscription %s not found for deletion", subscription.ID)
		return nil
	}

	record := records[0]
	record.Set("status", "canceled")
	if err := app.Save(record); err != nil {
		return err
	}

	// Update user subscription status
	if err := updateUserSubscriptionStatus(app, subscription.Customer, "canceled"); err != nil {
		log.Printf("Failed to update user subscription status: %v", err)
	}

	log.Printf("Subscription %s marked as canceled", subscription.ID)
	return nil
}

// handleInvoicePaid processes invoice.paid events
func handleInvoicePaid(app *pocketbase.PocketBase, invoice *StripeInvoice) error {
	log.Printf("Invoice %s paid: amount=%d %s", invoice.ID, invoice.AmountPaid, invoice.Currency)
	return nil
}

// handleInvoicePaymentFailed processes invoice.payment_failed events
func handleInvoicePaymentFailed(app *pocketbase.PocketBase, invoice *StripeInvoice) error {
	log.Printf("Invoice %s payment failed", invoice.ID)

	// Update subscription status to past_due
	if invoice.Subscription != "" {
		subscriptionsCollection, err := app.FindCollectionByNameOrId("subscriptions")
		if err != nil {
			return err
		}

		records, err := app.FindRecordsByFilter(
			subscriptionsCollection,
			"stripe_subscription_id = {:subId}",
			"-created",
			1,
			0,
			map[string]any{"subId": invoice.Subscription},
		)

		if err == nil && len(records) > 0 {
			record := records[0]
			record.Set("status", "past_due")
			app.Save(record)
		}
	}

	return nil
}

// updateUserSubscriptionStatus updates the user's subscription_status field
func updateUserSubscriptionStatus(app *pocketbase.PocketBase, stripeCustomerId, status string) error {
	usersCollection, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return err
	}

	records, err := app.FindRecordsByFilter(
		usersCollection,
		"stripe_customer_id = {:customerId}",
		"-created",
		1,
		0,
		map[string]any{"customerId": stripeCustomerId},
	)

	if err != nil || len(records) == 0 {
		return nil
	}

	user := records[0]
	user.Set("subscription_status", status)
	return app.Save(user)
}
