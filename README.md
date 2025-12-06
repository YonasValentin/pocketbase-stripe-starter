# PocketBase Stripe Starter

A minimal PocketBase backend with Stripe subscription management. Handles webhooks, syncs subscription status, and provides middleware for protecting routes.

## Quick Start

```bash
# Clone and build
git clone https://github.com/YonasValentin/pocketbase-stripe-starter.git
cd pocketbase-stripe-starter
go build -o pocketbase-stripe

# Set environment variables
export STRIPE_WEBHOOK_SECRET=whsec_...

# Run
./pocketbase-stripe serve
```

## Features

- Stripe webhook handler at `/api/stripe/webhook`
- Automatic subscription status sync to user records
- Subscription and plan collections with proper indexes
- Middleware for subscription-gated routes

## Stripe Setup

### 1. Create Products and Prices

In your Stripe Dashboard, create products and prices. Note the price IDs for your checkout integration.

### 2. Configure Webhooks

Add a webhook endpoint pointing to `https://your-domain.com/api/stripe/webhook` with these events:

- `checkout.session.completed`
- `customer.subscription.created`
- `customer.subscription.updated`
- `customer.subscription.deleted`
- `invoice.paid`
- `invoice.payment_failed`

Copy the signing secret to `STRIPE_WEBHOOK_SECRET`.

### 3. Checkout Integration

When creating a Stripe Checkout session, set `client_reference_id` to the PocketBase user ID:

```javascript
const session = await stripe.checkout.sessions.create({
  mode: 'subscription',
  client_reference_id: userId, // PocketBase user ID
  customer_email: userEmail,
  line_items: [{ price: 'price_xxx', quantity: 1 }],
  success_url: 'https://your-app.com/success',
  cancel_url: 'https://your-app.com/cancel',
});
```

## Collections

### Users (extended)

| Field | Type | Description |
|-------|------|-------------|
| stripe_customer_id | text | Stripe customer ID |
| subscription_status | select | active, trialing, past_due, canceled, unpaid, incomplete |

### Subscriptions

| Field | Type | Description |
|-------|------|-------------|
| stripe_subscription_id | text | Unique subscription ID |
| stripe_customer_id | text | Customer ID (indexed) |
| stripe_price_id | text | Price ID |
| stripe_product_id | text | Product ID |
| status | select | Subscription status |
| current_period_start | date | Billing period start |
| current_period_end | date | Billing period end |
| cancel_at_period_end | bool | Cancellation scheduled |
| user | relation | Link to users collection |

### Plans

| Field | Type | Description |
|-------|------|-------------|
| name | text | Display name |
| stripe_product_id | text | Stripe product ID |
| stripe_price_id | text | Stripe price ID |
| price | number | Price amount |
| interval | select | month, year |
| features | json | Feature list |
| active | bool | Available for purchase |

## Middleware Usage

Protect routes that require an active subscription:

```go
app.OnServe().BindFunc(func(se *core.ServeEvent) error {
    se.Router.GET("/api/premium/data", func(e *core.RequestEvent) error {
        // Your premium endpoint logic
        return e.JSON(http.StatusOK, map[string]string{"data": "premium content"})
    }).BindFunc(RequireActiveSubscription(app))

    return se.Next()
})
```

Allow specific statuses:

```go
se.Router.GET("/api/feature", handler).BindFunc(
    RequireSubscriptionStatus(app, "active", "trialing"),
)
```

Check subscription programmatically:

```go
if IsSubscribed(app, userId) {
    // User has active subscription
}

subscription, err := GetUserSubscription(app, userId)
if subscription != nil {
    priceId := subscription.GetString("stripe_price_id")
}
```

## Environment Variables

| Variable | Description |
|----------|-------------|
| STRIPE_WEBHOOK_SECRET | Webhook signing secret from Stripe Dashboard |

## Local Development

Use Stripe CLI to forward webhooks locally:

```bash
stripe listen --forward-to localhost:8090/api/stripe/webhook
```

## License

MIT
