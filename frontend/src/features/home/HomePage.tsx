import { useQuery } from "@tanstack/react-query";
import { ArrowUpRight } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router-dom";
import type { HomepageBanner, Product } from "../../services/api";
import {
    getBestSellers,
    getDeals,
    getHomepageBanner,
} from "../../services/api";
import ProductCard from "../../components/ui/ProductCard";
import "./home.css";

function HomepageHero({ banner }: { banner: HomepageBanner }) {
    const [imageUnavailable, setImageUnavailable] = useState(false);

    return (
        <section className="homepage-hero" aria-labelledby="homepage-hero-title">
            {banner.image_url && !imageUnavailable && (
                <img
                    className="homepage-hero__image"
                    src={banner.image_url}
                    alt=""
                    onError={() => setImageUnavailable(true)}
                />
            )}
            <div className="homepage-hero__content">
                <h1 id="homepage-hero-title">{banner.title}</h1>
                <p>{banner.description}</p>
                {banner.link_url && (
                    <Link className="homepage-hero__link" to={banner.link_url}>
                        View offer
                        <ArrowUpRight aria-hidden="true" size={18} />
                    </Link>
                )}
            </div>
        </section>
    );
}

interface ProductSectionProps {
    title: string;
    products: Product[] | undefined;
    isPending: boolean;
    isError: boolean;
}

function ProductSection({ title, products, isPending, isError }: ProductSectionProps) {
    const sectionId = title.toLowerCase().replaceAll(" ", "-");

    return (
        <section className="homepage-section" aria-labelledby={`${sectionId}-title`}>
            <div className="homepage-section__header">
                <h2 id={`${sectionId}-title`}>{title}</h2>
            </div>
            {isPending ? (
                <p className="homepage-status" aria-live="polite" aria-busy="true">
                    Loading {title.toLowerCase()}…
                </p>
            ) : isError ? (
                <p className="homepage-status" role="alert">
                    {title} couldn’t be loaded right now. Please try again later.
                </p>
            ) : !products?.length ? (
                <p className="homepage-status" aria-live="polite">
                    No {title.toLowerCase()} are available right now.
                </p>
            ) : (
                <div className="product-grid">
                    {products.map((product) => (
                        <ProductCard key={product.id} product={product} />
                    ))}
                </div>
            )}
        </section>
    );
}

export default function HomePage() {
    const bannerQuery = useQuery({
        queryKey: ["homepage", "banner"],
        queryFn: getHomepageBanner,
    });
    const bestSellersQuery = useQuery({
        queryKey: ["homepage", "best-sellers"],
        queryFn: getBestSellers,
    });
    const dealsQuery = useQuery({
        queryKey: ["homepage", "deals"],
        queryFn: getDeals,
    });

    return (
        <div className="container homepage">
            {bannerQuery.isPending ? (
                <section className="homepage-hero homepage-hero--status" aria-busy="true">
                    <p className="homepage-status" aria-live="polite">
                        Loading featured banner…
                    </p>
                </section>
            ) : bannerQuery.isError ? (
                <section className="homepage-hero homepage-hero--status" role="alert">
                    <p className="homepage-status">
                        The featured banner is unavailable right now. Please try again later.
                    </p>
                </section>
            ) : (
                <HomepageHero banner={bannerQuery.data} />
            )}

            <ProductSection
                title="Best sellers"
                products={bestSellersQuery.data}
                isPending={bestSellersQuery.isPending}
                isError={bestSellersQuery.isError}
            />
            <ProductSection
                title="Deals"
                products={dealsQuery.data}
                isPending={dealsQuery.isPending}
                isError={dealsQuery.isError}
            />
        </div>
    );
}