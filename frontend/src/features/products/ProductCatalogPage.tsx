import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { useSearchParams } from "react-router-dom";
import ProductCard from "../../components/ui/ProductCard";
import { getProducts } from "../../services/api";
import type { ProductQuery, ProductSort } from "../../services/api";
import "./product-catalog.css";

const platforms = ["PC", "PlayStation 5", "Xbox Series X|S", "Nintendo Switch"];
const regions = ["Global", "Europe", "North America"];

function readMinorPrice(value: string | null): number | null {
    if (value === null || !/^\d+$/.test(value)) {
        return null;
    }

    const price = Number(value);
    return Number.isSafeInteger(price) ? price : null;
}

function parseEuroPrice(value: string): { valid: boolean; minorUnits: number | null } {
    const trimmed = value.trim();
    if (!trimmed) {
        return { valid: true, minorUnits: null };
    }

    if (!/^\d+(?:[.,]\d{1,2})?$/.test(trimmed)) {
        return { valid: false, minorUnits: null };
    }

    const [euros, cents = ""] = trimmed.replace(",", ".").split(".");
    const minorUnits = Number(euros) * 100 + Number(cents.padEnd(2, "0"));
    return Number.isSafeInteger(minorUnits)
        ? { valid: true, minorUnits }
        : { valid: false, minorUnits: null };
}

function formatEuroInput(minorUnits: number | null): string {
    return minorUnits === null ? "" : (minorUnits / 100).toFixed(2);
}

function ProductCatalog() {
    const [searchParams, setSearchParams] = useSearchParams();
    const search = searchParams.get("search") ?? "";
    const platformParam = searchParams.get("platform") ?? "";
    const regionParam = searchParams.get("region") ?? "";
    const platform = platforms.includes(platformParam) ? platformParam : "";
    const region = regions.includes(regionParam) ? regionParam : "";
    const minPriceParam = searchParams.get("min_price");
    const maxPriceParam = searchParams.get("max_price");
    const minPrice = readMinorPrice(minPriceParam);
    const maxPrice = readMinorPrice(maxPriceParam);
    const sortParam = searchParams.get("sort");
    const sort: ProductSort | undefined =
        sortParam === "price_asc" || sortParam === "price_desc" || sortParam === "name_asc"
            ? sortParam
            : undefined;
    const invalidPriceRange = minPrice !== null && maxPrice !== null && minPrice > maxPrice;

    const [minPriceInput, setMinPriceInput] = useState(formatEuroInput(minPrice));
    const [maxPriceInput, setMaxPriceInput] = useState(formatEuroInput(maxPrice));
    const [priceError, setPriceError] = useState("");

    // URL navigation is the source of truth for these editable filter drafts.
    useEffect(() => {
        // oxlint-disable-next-line react/set-state-in-effect
        setMinPriceInput(formatEuroInput(readMinorPrice(minPriceParam)));
        setMaxPriceInput(formatEuroInput(readMinorPrice(maxPriceParam)));
        setPriceError("");
    }, [minPriceParam, maxPriceParam]);

    const productQuery: ProductQuery = {
        platform: platform || undefined,
        region: region || undefined,
        min_price: minPrice ?? undefined,
        max_price: maxPrice ?? undefined,
        sort,
        search: search || undefined,
    };

    const productsQuery = useQuery({
        queryKey: ["products", productQuery],
        queryFn: () => getProducts(productQuery),
        enabled: !invalidPriceRange,
    });

    function updateParam(key: string, value: string) {
        const nextParams = new URLSearchParams(searchParams);
        if (value) {
            nextParams.set(key, value);
        } else {
            nextParams.delete(key);
        }
        setSearchParams(nextParams);
    }

    function applyPriceFilter(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        const minimum = parseEuroPrice(minPriceInput);
        const maximum = parseEuroPrice(maxPriceInput);

        if (!minimum.valid || !maximum.valid) {
            setPriceError("Enter prices using euros and up to two decimal places.");
            return;
        }

        if (minimum.minorUnits !== null && maximum.minorUnits !== null && minimum.minorUnits > maximum.minorUnits) {
            setPriceError("Minimum price cannot be greater than maximum price.");
            return;
        }

        setPriceError("");
        const nextParams = new URLSearchParams(searchParams);
        if (minimum.minorUnits === null) {
            nextParams.delete("min_price");
        } else {
            nextParams.set("min_price", String(minimum.minorUnits));
        }
        if (maximum.minorUnits === null) {
            nextParams.delete("max_price");
        } else {
            nextParams.set("max_price", String(maximum.minorUnits));
        }
        setSearchParams(nextParams);
    }

    function clearFilters() {
        setPriceError("");
        setMinPriceInput("");
        setMaxPriceInput("");
        setSearchParams(new URLSearchParams());
    }

    return (
        <div className="container catalog-page">
            <header className="catalog-heading">
                <div>
                    <p className="catalog-eyebrow">Discover your next game</p>
                    <h1 id="catalog-title">Game catalog</h1>
                </div>
            </header>

            <div className="catalog-content">
                <aside className="catalog-filters" aria-label="Product filters">
                    <div className="catalog-filters__heading">
                        <h2>Filters</h2>
                        <button className="catalog-clear-button" type="button" onClick={clearFilters}>
                            Clear all
                        </button>
                    </div>

                    <label className="catalog-field">
                        <span>Platform</span>
                        <select value={platform} onChange={(event) => updateParam("platform", event.target.value)}>
                            <option value="">All platforms</option>
                            {platforms.map((option) => (
                                <option key={option} value={option}>{option}</option>
                            ))}
                        </select>
                    </label>

                    <label className="catalog-field">
                        <span>Region</span>
                        <select value={region} onChange={(event) => updateParam("region", event.target.value)}>
                            <option value="">All regions</option>
                            {regions.map((option) => (
                                <option key={option} value={option}>{option}</option>
                            ))}
                        </select>
                    </label>

                    <form className="catalog-price-filter" onSubmit={applyPriceFilter}>
                        <p className="catalog-field__title">Price range (EUR)</p>
                        <div className="catalog-price-filter__inputs">
                            <label className="catalog-field">
                                <span>Minimum</span>
                                <input
                                    type="text"
                                    inputMode="decimal"
                                    placeholder="0.00"
                                    value={minPriceInput}
                                    onChange={(event) => {
                                        setMinPriceInput(event.target.value);
                                        setPriceError("");
                                    }}
                                />
                            </label>
                            <label className="catalog-field">
                                <span>Maximum</span>
                                <input
                                    type="text"
                                    inputMode="decimal"
                                    placeholder="No limit"
                                    value={maxPriceInput}
                                    onChange={(event) => {
                                        setMaxPriceInput(event.target.value);
                                        setPriceError("");
                                    }}
                                />
                            </label>
                        </div>
                        {priceError && <p className="catalog-price-error" role="alert">{priceError}</p>}
                        {invalidPriceRange && !priceError && (
                            <p className="catalog-price-error" role="alert">
                                Minimum price cannot be greater than maximum price.
                            </p>
                        )}
                        <button className="catalog-apply-button" type="submit">Apply price</button>
                    </form>
                </aside>

                <section className="catalog-results" aria-labelledby="catalog-results-title">
                    <div className="catalog-results__toolbar">
                        <h2 id="catalog-results-title">All products</h2>
                        <label className="catalog-sort">
                            <span>Sort by</span>
                            <select
                                value={sort ?? ""}
                                onChange={(event) => updateParam("sort", event.target.value)}
                            >
                                <option value="">Default order</option>
                                <option value="price_asc">Price: low to high</option>
                                <option value="price_desc">Price: high to low</option>
                                <option value="name_asc">Name: A to Z</option>
                            </select>
                        </label>
                    </div>

                    {invalidPriceRange ? (
                        <p className="catalog-status" role="alert">Adjust the price range to see products.</p>
                    ) : productsQuery.isPending ? (
                        <p className="catalog-status" aria-live="polite" aria-busy="true">Loading products…</p>
                    ) : productsQuery.isError ? (
                        <p className="catalog-status" role="alert">
                            Products couldn’t be loaded right now. Please try again later.
                        </p>
                    ) : productsQuery.data.length === 0 ? (
                        <p className="catalog-status" aria-live="polite">
                            No products match your search and filters.
                        </p>
                    ) : (
                        <>
                            <p className="catalog-result-count" aria-live="polite">
                                {productsQuery.data.length} {productsQuery.data.length === 1 ? "product" : "products"}
                            </p>
                            <div className="catalog-product-grid">
                                {productsQuery.data.map((product) => (
                                    <ProductCard key={product.id} product={product} />
                                ))}
                            </div>
                        </>
                    )}
                </section>
            </div>
        </div>
    );
}

export default function ProductCatalogPage() {
    return <ProductCatalog />;
}