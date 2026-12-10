import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import type { Offer, Product } from "../../services/api";

export interface CartItem {
    product: Product;
    offer: Offer;
    quantity: number;
}

type AddToCartResult = "added" | "limit";

interface CartState {
    items: CartItem[];
    addItem: (product: Product, offer: Offer) => AddToCartResult;
    updateOffers: (offers: Offer[]) => void;
    setQuantity: (offerId: number, quantity: number) => void;
    removeItem: (offerId: number) => void;
    clearCart: () => void;
}

export const useCartStore = create<CartState>()(
    persist(
        (set) => ({
            items: [],
            addItem: (product, offer) => {
                let result: AddToCartResult = "limit";

                set((state) => {
                    if (offer.available_stock <= 0) return state;

                    const existingItem = state.items.find((item) => item.offer.id === offer.id);
                    if (!existingItem) {
                        result = "added";
                        return { items: [...state.items, { product, offer, quantity: 1 }] };
                    }

                    const quantity = Math.min(
                        Math.max(1, existingItem.quantity) + 1,
                        offer.available_stock,
                    );
                    if (quantity > existingItem.quantity) result = "added";

                    return {
                        items: state.items.map((item) => item.offer.id === offer.id
                            ? { product, offer, quantity }
                            : item),
                    };
                });

                return result;
            },
            updateOffers: (offers) => set((state) => {
                const offersById = new Map(offers.map((offer) => [offer.id, offer]));
                return {
                    items: state.items.map((item) => {
                        const offer = offersById.get(item.offer.id);
                        return offer ? { ...item, offer } : item;
                    }),
                };
            }),
            setQuantity: (offerId, quantity) => set((state) => ({
                items: state.items.map((item) => {
                    if (item.offer.id !== offerId) return item;

                    const stock = item.offer.available_stock;
                    if (stock <= 0) return { ...item, quantity: 0 };

                    const nextQuantity = Number.isFinite(quantity) ? Math.floor(quantity) : 1;
                    return {
                        ...item,
                        quantity: Math.min(stock, Math.max(1, nextQuantity)),
                    };
                }),
            })),
            removeItem: (offerId) => set((state) => ({
                items: state.items.filter((item) => item.offer.id !== offerId),
            })),
            clearCart: () => set({ items: [] }),
        }),
        {
            name: "marketplace-cart",
            storage: createJSONStorage(() => localStorage),
            partialize: (state) => ({ items: state.items }),
        },
    ),
);