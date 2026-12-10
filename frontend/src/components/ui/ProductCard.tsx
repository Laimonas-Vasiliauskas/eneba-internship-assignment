import { Gamepad2 } from "lucide-react";
import { Link } from "react-router-dom";
import { useState } from "react";
import type { Product } from "../../services/api";
import "./ProductCard.css";

const euroFormatter = new Intl.NumberFormat("en-IE", {
    style: "currency",
    currency: "EUR",
});

interface ProductCardProps {
    product: Product;
}

export default function ProductCard({ product }: ProductCardProps) {
    const [imageUnavailable, setImageUnavailable] = useState(false);
    const hasImage = Boolean(product.image_url) && !imageUnavailable;
    const formattedPrice =
        product.min_price !== null && product.currency === "EUR"
            ? euroFormatter.format(product.min_price / 100)
            : null;

    return (
        <Link className="product-card" to={`/products/${product.id}`}>
            <div className="product-card__image-wrap">
                {hasImage ? (
                    <img
                        className="product-card__image"
                        src={product.image_url!}
                        alt=""
                        loading="lazy"
                        onError={() => setImageUnavailable(true)}
                    />
                ) : (
                    <div
                        className="product-card__image-fallback"
                        role="img"
                        aria-label={`${product.name} image unavailable`}
                    >
                        <Gamepad2 aria-hidden="true" size={36} />
                    </div>
                )}
            </div>
            <div className="product-card__content">
                <div className="product-card__metadata">
                    <span>{product.platform}</span>
                    <span>{product.region}</span>
                </div>
                <h3 className="product-card__name">{product.name}</h3>
                <div className="product-card__price-group">
                    {formattedPrice ? (
                        <>
                            <span className="product-card__price-label">From</span>
                            <p className="product-card__price">{formattedPrice}</p>
                        </>
                    ) : (
                        <p className="product-card__price product-card__price--unavailable">
                            Currently unavailable
                        </p>
                    )}
                </div>
            </div>
        </Link>
    );
}