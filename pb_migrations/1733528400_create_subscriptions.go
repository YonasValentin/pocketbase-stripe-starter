package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		// Add Stripe fields to users collection
		usersCollection, err := app.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}

		// Add stripe_customer_id field
		usersCollection.Fields.Add(&core.TextField{
			Name:     "stripe_customer_id",
			Required: false,
		})

		// Add subscription_status field
		usersCollection.Fields.Add(&core.SelectField{
			Name:     "subscription_status",
			Required: false,
			Values:   []string{"active", "trialing", "past_due", "canceled", "unpaid", "incomplete"},
		})

		if err := app.Save(usersCollection); err != nil {
			return err
		}

		// Create subscriptions collection
		subscriptions := core.NewBaseCollection("subscriptions")

		subscriptions.Fields.Add(&core.TextField{
			Name:     "stripe_subscription_id",
			Required: true,
		})

		subscriptions.Fields.Add(&core.TextField{
			Name:     "stripe_customer_id",
			Required: true,
		})

		subscriptions.Fields.Add(&core.TextField{
			Name:     "stripe_price_id",
			Required: false,
		})

		subscriptions.Fields.Add(&core.TextField{
			Name:     "stripe_product_id",
			Required: false,
		})

		subscriptions.Fields.Add(&core.SelectField{
			Name:     "status",
			Required: true,
			Values:   []string{"active", "trialing", "past_due", "canceled", "unpaid", "incomplete", "incomplete_expired", "paused"},
		})

		subscriptions.Fields.Add(&core.DateField{
			Name:     "current_period_start",
			Required: false,
		})

		subscriptions.Fields.Add(&core.DateField{
			Name:     "current_period_end",
			Required: false,
		})

		subscriptions.Fields.Add(&core.BoolField{
			Name:     "cancel_at_period_end",
			Required: false,
		})

		// Add relation to user
		subscriptions.Fields.Add(&core.RelationField{
			Name:          "user",
			CollectionId:  usersCollection.Id,
			Required:      false,
			MaxSelect:     1,
		})

		// Set up indexes
		subscriptions.Indexes = []string{
			"CREATE UNIQUE INDEX idx_stripe_subscription_id ON subscriptions (stripe_subscription_id)",
			"CREATE INDEX idx_stripe_customer_id ON subscriptions (stripe_customer_id)",
		}

		if err := app.Save(subscriptions); err != nil {
			return err
		}

		// Create plans collection
		plans := core.NewBaseCollection("plans")

		plans.Fields.Add(&core.TextField{
			Name:     "name",
			Required: true,
		})

		plans.Fields.Add(&core.TextField{
			Name:     "stripe_product_id",
			Required: true,
		})

		plans.Fields.Add(&core.TextField{
			Name:     "stripe_price_id",
			Required: true,
		})

		plans.Fields.Add(&core.NumberField{
			Name:     "price",
			Required: true,
		})

		plans.Fields.Add(&core.SelectField{
			Name:     "interval",
			Required: true,
			Values:   []string{"month", "year"},
		})

		plans.Fields.Add(&core.JSONField{
			Name:     "features",
			Required: false,
		})

		plans.Fields.Add(&core.BoolField{
			Name:     "active",
			Required: false,
		})

		if err := app.Save(plans); err != nil {
			return err
		}

		return nil
	}, func(app core.App) error {
		// Revert migration
		if collection, err := app.FindCollectionByNameOrId("plans"); err == nil {
			app.Delete(collection)
		}

		if collection, err := app.FindCollectionByNameOrId("subscriptions"); err == nil {
			app.Delete(collection)
		}

		return nil
	})
}
