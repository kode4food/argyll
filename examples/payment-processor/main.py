"""Payment processor step - async payment processing."""

import os
import random
import threading
import time
from datetime import datetime

from argyll import AsyncContext, Client, StepContext
from argyll.errors import HTTPError

ARGYLL_URL = os.getenv("ARGYLL_URL", "http://localhost:8080")

# Client expects base_url without /engine path prefix
client = Client(ARGYLL_URL)
payments = {}
refunds = set()
payments_lock = threading.Lock()

PAYMENT_RESULT_SCHEMA = {
    "description": "completed payment",
    "type": "object",
    "properties": {
        "order_id": {"type": "string"},
        "amount": {"type": "number"},
        "status": {"type": "string"},
        "payment_id": {"type": "string"},
        "processed_at": {"type": "string"},
    },
    "required": [
        "order_id",
        "amount",
        "status",
        "payment_id",
        "processed_at",
    ],
}


def handle_payment(ctx: StepContext, args: dict) -> dict:
    """Process payment asynchronously."""
    token = ctx.metadata.get("work_token")
    if not token:
        raise HTTPError(400, "work token required")

    order = args.get("order")
    if not isinstance(order, dict):
        raise HTTPError(400, "order must be an object")

    order_id = order.get("id", "")
    grand_total = order.get("grand_total", 0.0)
    payment_method = order.get("payment_method", "")

    print(
        f"Processing payment (async): order_id={order_id}, "
        f"amount={grand_total}, method={payment_method}"
    )

    # Extract webhook URL from metadata
    webhook_url = ctx.metadata.get("webhook_url")
    if not webhook_url:
        keys = list(ctx.metadata.keys())
        print(f"ERROR: No webhook_url in metadata. Keys: {keys}")
        print(f"Metadata: {ctx.metadata}")
        raise HTTPError(400, "Argyll-Webhook-URL header not found")

    async_ctx = AsyncContext(context=ctx, webhook_url=webhook_url)

    with payments_lock:
        is_retry = token in payments
        outputs = payments.get(token)
        if not is_retry:
            payments[token] = None

    if is_retry:
        if outputs is not None:
            threading.Thread(
                target=async_ctx.success, args=(outputs,), daemon=True
            ).start()
        return {}

    def process_payment():
        """Background payment processing."""
        print(
            f"Starting async payment processing: "
            f"order_id={order_id}, flow_id={async_ctx.flow_id}"
        )

        # Simulate processing time (5-10 seconds)
        processing_time = 5 + random.randint(0, 5)
        time.sleep(processing_time)

        # Randomly succeed or fail (50/50)
        success = random.random() < 0.5

        if success:
            payment_result = {
                "order_id": order_id,
                "amount": grand_total,
                "status": "completed",
                "payment_id": f"PAY-{int(time.time())}",
                "processed_at": datetime.utcnow().isoformat() + "Z",
            }

            print(
                f"Payment completed successfully: order_id={order_id}, "
                f"payment_id={payment_result['payment_id']}, "
                f"amount={grand_total}"
            )

            outputs = {"payment_result": payment_result}
            with payments_lock:
                payments[token] = outputs
            async_ctx.success(outputs)

        else:
            failure_reasons = [
                "insufficient funds",
                "card declined",
                "expired payment method",
                "fraud detection triggered",
                "payment gateway timeout",
            ]
            reason = random.choice(failure_reasons)

            print(f"Payment failed: order_id={order_id}, reason={reason}")

            try:
                async_ctx.fail(f"payment failed: {reason}")
            finally:
                with payments_lock:
                    del payments[token]

    threading.Thread(target=process_payment, daemon=True).start()

    return {}


def refund_payment(ctx: StepContext, args: dict) -> None:
    """Refund a completed payment."""
    token = ctx.metadata.get("work_token")
    if not token:
        raise HTTPError(400, "work token required")

    print(f"Attempting refund: token={token}")

    # Refunding an unknown or already refunded payment is a no-op, so a
    # repeated compensation cannot return the same money twice
    with payments_lock:
        outputs = payments.get(token)
        if outputs is None or token in refunds:
            print(f"Nothing to refund: token={token}")
            return
        refunds.add(token)

    payment = outputs["payment_result"]
    payment_id = payment["payment_id"]
    time.sleep(5 + random.randint(0, 5))

    print(
        f"Payment refunded: payment_id={payment_id}, "
        f"order_id={payment.get('order_id')}, "
        f"amount={payment.get('amount')}"
    )


if __name__ == "__main__":
    client.register_schema("payment_result", PAYMENT_RESULT_SCHEMA)
    client.new_step().with_name("Payment Processor") \
        .with_description("process payment asynchronously") \
        .with_tags(
            "domain:payments",
            "capability:process",
            "execution:async",
            "example",
            "demo:checkout",
        ) \
        .required("order") \
        .output("payment_result") \
        .with_compensate_handler(refund_payment) \
        .with_async_invoke() \
        .with_timeout(300000) \
        .start(handle_payment)
