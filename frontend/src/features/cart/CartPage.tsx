import { useState } from "react";
import { Gamepad2, Minus, Plus, Trash2 } from "lucide-react";
import { Link } from "react-router-dom";
import { useAuthStore } from "../auth/authStore";
import type { Product } from "../../services/api";
import { useCartStore } from "./cartStore";
import "./cart.css";

function formatMinorPrice(amount: number, currency: string): string {
    const formatter = new Intl.NumberFormat("en-IE", { style: "currency", currency });
    const fractionDigits = formatter.resolvedOptions().maximumFractionDigits ?? 2;
    return formatter.format(amount / 10 ** fractionDigits);
}

function CartArtwork({ product }: { product: Product }) {
    const [imageUnavailable, setImageUnavailable] = useState(false);

    return product.image_url && !imageUnavailable ? (
        <img
            src={product.image_url}
            alt=""
            onError={() => setImageUnavailable(true)}
        />
    ) : (
        <span className="cart-item__artwork-fallback" aria-hidden="true">
            <Gamepad2 size={32} />
        </span>
    );
}

export default function CartPage() {
    const items = useCartStore((state) => state.items);
    const setQuantity = useCartStore((state) => state.setQuantity);
    const removeItem = useCartStore((state) => state.removeItem);
    const authStatus = useAuthStore((state) => state.status);
    const totalsByCurrency = new Map<string, number>();

    for (const item of items) {
        totalsByCurrency.set(
            item.offer.currency,
            (totalsByCurrency.get(item.offer.currency) ?? 0) + item.offer.price * item.quantity,
        );
    }

    return (
        <div className="container cart-page">
            <h1>Shopping cart</h1>

            {items.length === 0 ? (
                <section className="cart-empty" aria-labelledby="cart-empty-title">
                    <Gamepad2 aria-hidden="true" size={42} />
                    <h2 id="cart-empty-title">Your cart is empty</h2>
                    <p>Browse the marketplace and add a game to get started.</p>
                    <Link className="cart-button" to="/products">Browse products</Link>
                </section>
            ) : (
                <div className="cart-layout">
                    <section className="cart-items" aria-label="Cart items">
                        {items.map(({ product, offer, quantity }) => (
                            <article className="cart-item" key={offer.id}>
                                <Link
                                    className="cart-item__artwork"
                                    to={`/products/${product.id}`}
                                    aria-label={`View ${product.name}`}
                                >
                                    <CartArtwork product={product} />
                                </Link>

                                <div className="cart-item__details">
                                    <Link to={`/products/${product.id}`}>
                                        <h2>{product.name}</h2>
                                    </Link>
                                    <p>{product.platform} · {product.region}</p>
                                    <p className="cart-item__seller">Sold by {offer.seller_name}</p>
                                    <p className="cart-item__stock">
                                        {offer.available_stock} available
                                    </p>
                                    <div className="cart-item__quantity" role="group" aria-label="Quantity controls">
                                        <button
                                            type="button"
                                            aria-label={`Decrease ${product.name} quantity`}
                                            disabled={quantity <= 1}
                                            onClick={() => setQuantity(offer.id, quantity - 1)}
                                        >
                                            <Minus aria-hidden="true" size={16} />
                                        </button>
                                        <span aria-live="polite">{quantity}</span>
                                        <button
                                            type="button"
                                            aria-label={`Increase ${product.name} quantity`}
                                            disabled={quantity >= offer.available_stock}
                                            onClick={() => setQuantity(offer.id, quantity + 1)}
                                        >
                                            <Plus aria-hidden="true" size={16} />
                                        </button>
                                    </div>
                                </div>

                                <div className="cart-item__price">
                                    <p>{formatMinorPrice(offer.price, offer.currency)} each</p>
                                    <strong>{formatMinorPrice(offer.price * quantity, offer.currency)}</strong>
                                    <button
                                        className="cart-item__remove"
                                        type="button"
                                        aria-label={`Remove ${product.name} from cart`}
                                        onClick={() => removeItem(offer.id)}
                                    >
                                        <Trash2 aria-hidden="true" size={17} />
                                        <span>Remove</span>
                                    </button>
                                </div>
                            </article>
                        ))}
                    </section>

                    <aside className="cart-summary" aria-labelledby="cart-summary-title">
                        <h2 id="cart-summary-title">Order summary</h2>
                        {Array.from(totalsByCurrency.entries()).map(([currency, amount]) => (
                            <div className="cart-summary__currency" key={currency}>
                                <div className="cart-summary__row">
                                    <span>Subtotal ({currency})</span>
                                    <strong>{formatMinorPrice(amount, currency)}</strong>
                                </div>
                                <div className="cart-summary__row cart-summary__total">
                                    <span>Total ({currency})</span>
                                    <strong>{formatMinorPrice(amount, currency)}</strong>
                                </div>
                            </div>
                        ))}
                        <p className="cart-summary__note">
                            Review your order and confirm the simulated payment to receive your digital keys.
                        </p>
                        {authStatus === "authenticated" ? (
                            <Link className="cart-button" to="/checkout">
                                Continue to checkout
                            </Link>
                        ) : authStatus === "checking" ? (
                            <button className="cart-button" type="button" disabled>
                                Checking sign-in…
                            </button>
                        ) : (
                            <Link
                                className="cart-button"
                                to="/login"
                                state={{
                                    from: { pathname: "/checkout" },
                                    notice: "Please sign in to continue to checkout.",
                                }}
                            >
                                Log in to checkout
                            </Link>
                        )}
                    </aside>
                </div>
            )}
        </div>
    );
}