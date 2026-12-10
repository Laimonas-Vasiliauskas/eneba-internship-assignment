import { useRef, useState } from "react";
import { CheckCircle2, CreditCard, Gamepad2 } from "lucide-react";
import { Link, useNavigate } from "react-router-dom";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, createCheckout, getProductOffers } from "../../services/api";
import type { CheckoutOrder, CheckoutRequestItem, Offer } from "../../services/api";
import { useAuthStore } from "../auth/authStore";
import type { CartItem } from "../cart/cartStore";
import { useCartStore } from "../cart/cartStore";
import "./checkout.css";

const MAX_OFFERS = 20;
const MAX_QUANTITY = 10;

interface Confirmation {
    order: CheckoutOrder;
    cartItems: CartItem[];
}

interface OfferChange {
    offerId: number;
    productName: string;
    previousPrice: number;
    previousCurrency: string;
    currentPrice: number;
    currentCurrency: string;
    previousStock: number;
    currentStock: number;
}

function formatMinorPrice(amount: number, currency: string): string {
    const formatter = new Intl.NumberFormat("en-IE", { style: "currency", currency });
    const fractionDigits = formatter.resolvedOptions().maximumFractionDigits ?? 2;
    return formatter.format(amount / 10 ** fractionDigits);
}

function getCartIssue(items: CartItem[]): string | null {
    if (items.length === 0) return "Your cart is empty. Add an offer before checking out.";
    if (items.length > MAX_OFFERS) return `Checkout supports up to ${MAX_OFFERS} different offers.`;

    const offerIDs = new Set<number>();
    for (const { offer, quantity } of items) {
        if (!Number.isSafeInteger(offer.id) || offer.id <= 0) {
            return "The cart contains an invalid offer. Remove it and try again.";
        }
        if (offerIDs.has(offer.id)) return "Each offer can only appear once in a checkout.";
        offerIDs.add(offer.id);

        if (!Number.isInteger(quantity) || quantity < 1 || quantity > MAX_QUANTITY) {
            return `Each offer must have a quantity between 1 and ${MAX_QUANTITY}.`;
        }
        if (offer.currency !== "EUR") {
            return "Checkout currently supports EUR offers only. Remove any other currencies from your cart.";
        }
    }

    return null;
}

function checkoutRequestItems(items: CartItem[]): CheckoutRequestItem[] {
    return items
        .map(({ offer, quantity }) => ({ offer_id: offer.id, quantity }))
        .sort((left, right) => left.offer_id - right.offer_id);
}

function checkoutRequestFingerprint(items: CheckoutRequestItem[]): string {
    return JSON.stringify(items.map(({ offer_id, quantity }) => [offer_id, quantity]));
}

function checkoutAttemptStorageKey(userID: number, fingerprint: string): string {
    return `checkout-attempt:${userID}:${fingerprint}`;
}

function getPendingCheckoutKey(userID: number, fingerprint: string): string | null {
    const key = sessionStorage.getItem(checkoutAttemptStorageKey(userID, fingerprint));
    return key && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(key)
        ? key
        : null;
}

function getOrCreateCheckoutKey(userID: number, fingerprint: string): string {
    const storageKey = checkoutAttemptStorageKey(userID, fingerprint);
    const existingKey = getPendingCheckoutKey(userID, fingerprint);
    if (existingKey) return existingKey;

    const key = crypto.randomUUID();
    sessionStorage.setItem(storageKey, key);
    return key;
}

function CheckoutConfirmation({ confirmation }: { confirmation: Confirmation }) {
    const { order, cartItems } = confirmation;

    return (
        <section className="checkout-confirmation" aria-labelledby="checkout-confirmation-title">
            <CheckCircle2 aria-hidden="true" size={48} />
            <h1 id="checkout-confirmation-title">Simulated order confirmed</h1>
            <p className="checkout-demo-notice" role="note">
                Simulation only: no payment was processed. The digital keys shown here are fake test codes and cannot be redeemed.
            </p>
            <p className="checkout-confirmation__order">Order #{order.order_id}</p>
            <p className="checkout-confirmation__total">
                Simulated total: {formatMinorPrice(order.total_price_minor, order.currency)}
            </p>

            <div className="checkout-confirmation__items">
                {order.items.map((purchasedItem) => {
                    const cartItem = cartItems.find((item) => item.offer.id === purchasedItem.offer_id);
                    return (
                        <article className="checkout-key-item" key={purchasedItem.offer_id}>
                            <h2>{cartItem?.product.name ?? `Offer ${purchasedItem.offer_id}`}</h2>
                            <p>Quantity: {purchasedItem.quantity}</p>
                            <p>Unit price: {formatMinorPrice(purchasedItem.unit_price_minor, order.currency)}</p>
                            {purchasedItem.keys.length > 0 ? (
                                <div>
                                    <h3>Digital keys</h3>
                                    <ul className="checkout-keys">
                                        {purchasedItem.keys.map((key) => (
                                            <li key={key}><code>{key}</code></li>
                                        ))}
                                    </ul>
                                </div>
                            ) : (
                                <p>Your keys will be available in your order details.</p>
                            )}
                        </article>
                    );
                })}
            </div>

            <div className="checkout-confirmation__actions">
                <Link className="checkout-button" to="/orders">View order history</Link>
                <Link className="checkout-button" to="/products">Continue browsing</Link>
            </div>
        </section>
    );
}

export default function CheckoutPage() {
    const items = useCartStore((state) => state.items);
    const clearCart = useCartStore((state) => state.clearCart);
    const updateOffers = useCartStore((state) => state.updateOffers);
    const accessToken = useAuthStore((state) => state.accessToken);
    const userID = useAuthStore((state) => state.user?.id);
    const logout = useAuthStore((state) => state.logout);
    const queryClient = useQueryClient();
    const navigate = useNavigate();
    const [isProcessing, setIsProcessing] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [confirmation, setConfirmation] = useState<Confirmation | null>(null);
    const [offerChanges, setOfferChanges] = useState<OfferChange[]>([]);
    const [needsOfferConfirmation, setNeedsOfferConfirmation] = useState(false);
    const [stockIssue, setStockIssue] = useState(false);
    const submissionInProgress = useRef(false);
    const cartIssue = getCartIssue(items);
    const allOffersAreEUR = items.every((item) => item.offer.currency === "EUR");
    const total = items.reduce(
        (sum, item) => sum + (item.offer.currency === "EUR" ? item.offer.price * item.quantity : 0),
        0,
    );

    async function submitCheckout(
        cartItems: CartItem[],
        requestItems: CheckoutRequestItem[],
        fingerprint: string,
        idempotencyKey: string,
    ) {
        if (!accessToken || userID === undefined) {
            throw new Error("Your session has expired. Please sign in again to complete checkout.");
        }
        const order = await createCheckout(requestItems, accessToken, idempotencyKey);
        if (userID !== undefined) {
            await queryClient.invalidateQueries({ queryKey: ["orders", userID] });
            sessionStorage.removeItem(checkoutAttemptStorageKey(userID, fingerprint));
        }
        setConfirmation({ order, cartItems });
        clearCart();
        setNeedsOfferConfirmation(false);
    }

    async function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (submissionInProgress.current) return;

        const validationError = getCartIssue(items);
        if (validationError) {
            setError(validationError);
            return;
        }

        if (!accessToken || userID === undefined) {
            logout();
            navigate("/login", {
                replace: true,
                state: {
                    from: { pathname: "/checkout" },
                    notice: "Your session has expired. Please sign in again to complete checkout.",
                },
            });
            return;
        }

        submissionInProgress.current = true;
        setError(null);
        setIsProcessing(true);
        const cartSnapshot = items;
        const requestItems = checkoutRequestItems(cartSnapshot);
        const fingerprint = checkoutRequestFingerprint(requestItems);
        const pendingKey = getPendingCheckoutKey(userID, fingerprint);

        try {
            const productIDs = [...new Set(cartSnapshot.map(({ product }) => product.id))];
            let offersByProduct: Map<number, Offer[]>;
            try {
                const productOffers = await Promise.all(
                    productIDs.map(async (productID) => [productID, await getProductOffers(productID)] as const),
                );
                offersByProduct = new Map(productOffers);
            } catch {
                if (pendingKey) {
                    await submitCheckout(cartSnapshot, requestItems, fingerprint, pendingKey);
                    return;
                }
                setError("Current offers could not be refreshed. No order was placed; check your connection and try again.");
                return;
            }

            const refreshedItems = cartSnapshot.map((item) => ({
                ...item,
                offer: offersByProduct.get(item.product.id)?.find(
                    (offer) => offer.id === item.offer.id && offer.product_id === item.product.id,
                ),
            }));
            const refreshedOffers = refreshedItems.flatMap(({ offer }) => offer ? [offer] : []);
            updateOffers(refreshedOffers);

            const unavailableItem = refreshedItems.find(({ offer }) => !offer);
            if (unavailableItem) {
                if (pendingKey) {
                    await submitCheckout(cartSnapshot, requestItems, fingerprint, pendingKey);
                    return;
                }
                setOfferChanges([]);
                setNeedsOfferConfirmation(false);
                setError(`${unavailableItem.product.name} is no longer available from this seller. Remove the offer from your cart to continue.`);
                return;
            }

            const availableItems = refreshedItems.filter(
                (item): item is CartItem => item.offer !== undefined,
            );
            const changes = availableItems.flatMap(({ product, offer }) => {
                const previousOffer = cartSnapshot.find((item) => item.offer.id === offer.id)?.offer;
                if (!previousOffer || (
                    previousOffer.price === offer.price
                    && previousOffer.currency === offer.currency
                    && previousOffer.available_stock === offer.available_stock
                )) {
                    return [];
                }

                return [{
                    offerId: offer.id,
                    productName: product.name,
                    previousPrice: previousOffer.price,
                    previousCurrency: previousOffer.currency,
                    currentPrice: offer.price,
                    currentCurrency: offer.currency,
                    previousStock: previousOffer.available_stock,
                    currentStock: offer.available_stock,
                }];
            });
            setOfferChanges(changes);

            const outOfStockItem = availableItems.find(({ offer, quantity }) => quantity > offer.available_stock);
            if (outOfStockItem && !pendingKey) {
                setStockIssue(true);
                setNeedsOfferConfirmation(changes.length > 0 || needsOfferConfirmation);
                setError(`${outOfStockItem.product.name} has only ${outOfStockItem.offer.available_stock} available. Adjust the quantity in your cart before checking out.`);
                return;
            }
            setStockIssue(false);

            if (changes.length > 0) {
                setNeedsOfferConfirmation(true);
                setError(null);
                return;
            }

            const validationError = getCartIssue(availableItems);
            if (validationError) {
                setError(validationError);
                return;
            }

            const idempotencyKey = pendingKey ?? getOrCreateCheckoutKey(userID, fingerprint);
            await submitCheckout(availableItems, requestItems, fingerprint, idempotencyKey);
        } catch (requestError) {
            if (requestError instanceof ApiError && requestError.status === 401) {
                logout();
                navigate("/login", {
                    replace: true,
                    state: {
                        from: { pathname: "/checkout" },
                        notice: "Your session has expired. Please sign in again to complete checkout.",
                    },
                });
                return;
            }

            setError(
                requestError instanceof ApiError && requestError.status === 409
                    ? "An offer is unavailable or has insufficient stock. Your cart is unchanged; review it and try again."
                    : requestError instanceof ApiError
                        ? requestError.message
                        : "Checkout could not be completed. Your cart is unchanged; please try again.",
            );
        } finally {
            submissionInProgress.current = false;
            setIsProcessing(false);
        }
    }

    if (confirmation) {
        return <div className="container checkout-page"><CheckoutConfirmation confirmation={confirmation} /></div>;
    }

    if (items.length === 0) {
        return (
            <div className="container checkout-page">
                <section className="checkout-empty">
                    <Gamepad2 aria-hidden="true" size={42} />
                    <h1>Your cart is empty</h1>
                    <p>Add a game offer before continuing to checkout.</p>
                    <Link className="checkout-button" to="/products">Browse products</Link>
                </section>
            </div>
        );
    }

    return (
        <div className="container checkout-page">
            <h1>Checkout</h1>
            <p className="checkout-demo-notice" role="note">
                Demo only: no real payment is processed. Checkout uses fake, non-redeemable test keys.
            </p>
            <div className="checkout-layout">
                <section className="checkout-panel" aria-labelledby="checkout-summary-title">
                    <h2 id="checkout-summary-title">Order summary</h2>
                    <div className="checkout-lines">
                        {items.map(({ product, offer, quantity }) => (
                            <article className="checkout-line" key={offer.id}>
                                <div>
                                    <h3>{product.name}</h3>
                                    <p>{offer.seller_name} · Quantity {quantity}</p>
                                    <p>{formatMinorPrice(offer.price, offer.currency)} each</p>
                                </div>
                                <strong>{formatMinorPrice(offer.price * quantity, offer.currency)}</strong>
                            </article>
                        ))}
                    </div>
                    {offerChanges.length > 0 && (
                        <div className="checkout-updates" role="status">
                            <p>These offer details changed since they were added to your cart:</p>
                            <ul>
                                {offerChanges.map((change) => (
                                    <li key={change.offerId}>
                                        <strong>{change.productName}</strong>
                                        <span>
                                            Price: {formatMinorPrice(change.previousPrice, change.previousCurrency)}
                                            {change.previousPrice !== change.currentPrice || change.previousCurrency !== change.currentCurrency
                                                ? ` → ${formatMinorPrice(change.currentPrice, change.currentCurrency)}`
                                                : " (unchanged)"}
                                        </span>
                                        {change.previousStock !== change.currentStock && (
                                            <span>Available stock: {change.previousStock} → {change.currentStock}</span>
                                        )}
                                    </li>
                                ))}
                            </ul>
                            <p>Review and confirm the updated offer details before payment.</p>
                        </div>
                    )}
                    <div className="checkout-total">
                        <span>Total (EUR)</span>
                        <strong>{allOffersAreEUR ? formatMinorPrice(total, "EUR") : "EUR offers only"}</strong>
                    </div>
                    <Link className="checkout-back-link" to="/cart">Review cart</Link>
                </section>

                <form className="checkout-payment" onSubmit={handleSubmit}>
                    <h2>Simulated payment</h2>
                    <p>This demo does not collect card details or contact a payment provider.</p>
                    <div className="checkout-payment__method">
                        <CreditCard aria-hidden="true" size={22} />
                        <div>
                            <strong>Test payment</strong>
                            <span>Payment is simulated for this order.</span>
                        </div>
                    </div>
                    {cartIssue && <p className="checkout-error" role="alert">{cartIssue}</p>}
                    {error && <p className="checkout-error" role="alert">{error}</p>}
                    <button className="checkout-button" type="submit" disabled={isProcessing || Boolean(cartIssue) || stockIssue}>
                        {isProcessing
                            ? "Checking offers…"
                            : cartIssue || stockIssue
                                ? "Review your cart"
                                : `${needsOfferConfirmation ? "Confirm offer updates and pay" : "Pay"} ${formatMinorPrice(total, "EUR")}`}
                    </button>
                    {isProcessing && <p className="checkout-processing" role="status">Checking the latest prices and stock before submitting your order.</p>}
                </form>
            </div>
        </div>
    );
}