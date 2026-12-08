'use client';

import { useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { fetchAPI } from '@/lib/api';

interface Product {
    sku: string;
    title: string;
    description: string;
    kind: 'ticket' | 'pass' | 'cosmetic';
    price_xtr: number;
    credits: number;
    duration_seconds?: number;
}

export default function ShopPage() {
    const [products, setProducts] = useState<Product[]>([]);
    const [selectedSKU, setSelectedSKU] = useState('pass_24h');
    const [loading, setLoading] = useState(true);
    const [paying, setPaying] = useState(false);
    const [message, setMessage] = useState('');

    useEffect(() => {
        loadProducts();
    }, []);

    const loadProducts = async () => {
        try {
            const res = await fetchAPI<{ products: Product[] }>('/shop/products');
            setProducts(res.products || []);
            if (res.products?.length && !res.products.some((p) => p.sku === selectedSKU)) {
                setSelectedSKU(res.products[0].sku);
            }
        } catch {
            setMessage('Product catalog is temporarily unavailable.');
        } finally {
            setLoading(false);
        }
    };

    const selected = useMemo(() => products.find((p) => p.sku === selectedSKU), [products, selectedSKU]);

    const buy = async () => {
        if (!selected) return;
        setPaying(true);
        setMessage('');
        try {
            const res = await fetchAPI<{ url: string }>('/payment/invoice', {
                method: 'POST',
                body: JSON.stringify({ sku: selected.sku }),
            });
            const tg = window.Telegram?.WebApp;
            if (!tg?.openInvoice) {
                setMessage('Open this shop inside Telegram to pay with Stars.');
                return;
            }
            tg.openInvoice(res.url, (status) => {
                if (status === 'paid') {
                    tg.showAlert?.('Purchase complete. Your reward is active.');
                    setMessage('Purchase complete. Return to the arena.');
                } else {
                    setMessage(`Payment ${status}.`);
                }
            });
        } catch (e: any) {
            setMessage(e.message || 'Payment failed.');
        } finally {
            setPaying(false);
        }
    };

    return (
        <div className="container relative overflow-hidden bg-black pb-32">
            <div className="absolute top-0 right-0 p-4 z-20">
                <Link href="/" className="w-8 h-8 rounded-full bg-[#222] text-white flex items-center justify-center font-bold">x</Link>
            </div>

            <div className="text-center pt-8 mb-8 relative z-10">
                <h1 className="text-4xl font-black text-white leading-tight mb-3">
                    FUEL THE RUN.<br />
                    <span className="text-primary">OWN THE WAR.</span>
                </h1>
                <p className="text-muted text-sm max-w-[300px] mx-auto">
                    Tickets, passes, and cosmetics are powered by Telegram Stars.
                </p>
            </div>

            {message && <div className="error-banner border-primary text-primary bg-green-900/10">{message}</div>}

            {loading ? (
                <div className="text-center text-primary font-mono animate-pulse">LOADING CATALOG...</div>
            ) : (
                <div className="flex flex-col gap-4 px-2 relative z-10">
                    {products.map((product) => {
                        const selectedPlan = selectedSKU === product.sku;
                        const isHero = product.sku === 'pass_24h';
                        return (
                            <button
                                key={product.sku}
                                onClick={() => setSelectedSKU(product.sku)}
                                className={`text-left p-5 rounded-xl border transition-all ${selectedPlan ? 'bg-[#1a1a1a] border-primary shadow-[0_0_24px_rgba(0,255,157,0.2)]' : 'bg-[#111] border-[#222] opacity-80 hover:opacity-100'}`}
                            >
                                <div className="flex justify-between items-start gap-4">
                                    <div>
                                        <div className="text-xs font-bold text-primary uppercase tracking-widest mb-1">{product.kind}</div>
                                        <div className="text-2xl font-black text-white">{product.title}</div>
                                    </div>
                                    {isHero && <span className="text-[10px] uppercase text-black bg-primary px-2 py-1 rounded font-black">Best</span>}
                                </div>
                                <p className="text-sm text-gray-400 mt-3 min-h-[42px]">{product.description}</p>
                                <div className="flex items-end justify-between mt-5">
                                    <div className="text-xs text-muted">
                                        {product.credits > 0 ? `${product.credits} ticket` : product.duration_seconds ? '24 hour access' : 'permanent unlock'}
                                    </div>
                                    <div className="text-3xl font-black text-white">{product.price_xtr}<span className="text-sm text-muted ml-1">XTR</span></div>
                                </div>
                            </button>
                        );
                    })}
                </div>
            )}

            <div className="fixed bottom-0 left-0 right-0 p-4 bg-gradient-to-t from-black via-black to-transparent z-50">
                <div className="max-w-[480px] mx-auto bg-[#1a1a1a] border border-[#333] p-2 rounded-xl flex items-center justify-between pl-4 pr-2 shadow-2xl">
                    <div className="text-xs text-muted">
                        {selected ? selected.title : 'Select product'}
                    </div>
                    <button onClick={buy} disabled={!selected || paying} className="btn w-auto px-5 py-3">
                        {paying ? 'OPENING...' : `${selected?.price_xtr || 0} XTR`}
                    </button>
                </div>
            </div>
        </div>
    );
}
