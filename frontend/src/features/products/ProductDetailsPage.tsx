import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Gamepad2 } from "lucide-react";
import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { ApiError, getProduct, getProductOffers } from "../../services/api";
import type { Product } from "../../services/api";
import { useCartStore } from "../cart/cartStore";
import "./product-details.css";

function formatMinorPrice(amount: number, currency: string): string {
    const formatter = new Intl.NumberFormat("en-IE", { style: "currency", currency });
    const fractionDigits = formatter.resolvedOptions().maximumFractionDigits ?? 2;
    return formatter.format(amount / 10 ** fractionDigits);
}

function ProductArtwork({ product }: { product: Product }) {
    const [imageUnavailable, setImageUnavailable] = useState(false);

    return (
        <div className="product-details__artwork">
            {product.image_url && !imageUnavailable ? (
                <img
                    className="product-details__image"
                    src={product.image_url}
                    alt={product.name}
                    onError={() => setImageUnavailable(true)}
                />
            ) : (
                <div
                    className="product-details__image-fallback"
                    role="img"
                    aria-label={`${product.name} image unavailable`}
                >
                    <Gamepad2 aria-hidden="true" size={48} />
                </div>
            )}
        </div>
    );
}

export default function ProductDetailsPage() {
    const { id } = useParams();
    const addItem = useCartStore((state) => state.addItem);
    const [cartNotice, setCartNotice] = useState<string | null>(null);
    const productId = id && /^\d+$/.test(id) ? Number(id) : Number.NaN;
    const validProductId = Number.isSafeInteger(productId) && productId > 0;

    const productQuery = useQuery({
        queryKey: ["product", id],
        queryFn: () => getProduct(productId),
        enabled: validProductId,
    });
    const offersQuery = useQuery({
        queryKey: ["product-offers", id],
        queryFn: () => getProductOffers(productId),
        enabled: validProductId && productQuery.isSuccess,
    });

    if (!validProductId) {
        return (
            <div className="container product-details-page">
                <p className="product-details__status" role="alert">Product not found.</p>
                <Link className="product-details__back" to="/products">
                    <ArrowLeft aria-hidden="true" size={18} /> Back to products
                </Link>
            </div>
        );
    }

    if (productQuery.isPending) {
        return (
            <div className="container product-details-page">
                <p className="product-details__status" aria-live="polite" aria-busy="true">
                    Loading product…
                </p>
            </div>
        );
    }

    if (productQuery.isError) {
        const notFound = productQuery.error instanceof ApiError && productQuery.error.status === 404;
        return (
            <div className="container product-details-page">
                <p className="product-details__status" role="alert">
                    {notFound
                        ? "Product not found."
                        : "This product couldn’t be loaded right now. Please try again later."}
                </p>
                <Link className="product-details__back" to="/products">
                    <ArrowLeft aria-hidden="true" size={18} /> Back to products
                </Link>
            </div>
        );
    }

    const product = productQuery.data;

    return (
        <div className="container product-details-page">
            <Link className="product-details__back" to="/products">
                <ArrowLeft aria-hidden="true" size={18} /> Back to products
            </Link>

            <div className="product-details__main">
                <ProductArtwork key={product.id} product={product} />
                <section className="product-details__summary" aria-labelledby="product-details-title">
                    <div className="product-details__metadata">
                        <span>{product.platform}</span>
                        <span>{product.region}</span>
                        <span>{product.category}</span>
                    </div>
                    <h1 id="product-details-title">{product.name}</h1>
                    <p className="product-details__description">
                        {product.description || "No description is available for this product."}
                    </p>
                </section>
            </div>

            <section className="product-details__offers" aria-labelledby="product-offers-title">
                <div className="product-details__offers-heading">
                    <h2 id="product-offers-title">Available offers</h2>
                    {offersQuery.isSuccess && (
                        <span>{offersQuery.data.length} {offersQuery.data.length === 1 ? "offer" : "offers"}</span>
                    )}
                </div>

                {offersQuery.isPending ? (
                    <p className="product-details__status" aria-live="polite" aria-busy="true">
                        Loading seller offers…
                    </p>
                ) : offersQuery.isError ? (
                    <p className="product-details__status" role="alert">
                        Seller offers couldn’t be loaded right now. Please try again later.
                    </p>
                ) : offersQuery.data.length === 0 ? (
                    <p className="product-details__status" aria-live="polite">
                        There are no offers available for this product.
                    </p>
                ) : (
                    <div className="product-details__offer-list">
                        {offersQuery.data.map((offer) => (
                            <article className="product-offer" key={offer.id}>
                                <div className="product-offer__seller">
                                    <h3>{offer.seller_name}</h3>
                                    <p className={offer.available_stock > 0 ? "" : "product-offer__sold-out"}>
                                        {offer.available_stock > 0
                                            ? `${offer.available_stock} in stock`
                                            : "Sold out"}
                                    </p>
                                </div>
                                <p className="product-offer__price">
                                    {formatMinorPrice(offer.price, offer.currency)}
                                </p>
                                <button
                                    type="button"
                                    disabled={offer.available_stock <= 0}
                                    onClick={() => {
                                        const result = addItem(product, offer);
                                        setCartNotice(
                                            result === "added"
                                                ? `${product.name} added to your cart.`
                                                : "Your cart already has the maximum available quantity for this offer.",
                                        );
                                    }}
                                >
                                    Add to cart
                                </button>
                            </article>
                        ))}
                    </div>
                )}
                {cartNotice && <p className="product-details__status" role="status">{cartNotice}</p>}
            </section>
        </div>
    );
}