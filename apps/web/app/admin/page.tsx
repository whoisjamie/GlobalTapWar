'use client';

import { useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import Link from 'next/link';
import { fetchAPI } from '@/lib/api';

interface AdminOverview {
    users: number;
    active_wars: number;
    ended_wars: number;
    valid_results: number;
    payments_paid: number;
    revenue_xtr: number;
    active_groups: number;
    shadow_banned: number;
}

interface Payment {
    id: number;
    user_id: number;
    sku: string;
    amount: number;
    currency: string;
    status: string;
    created_at: string;
}

interface Product {
    sku: string;
    title: string;
    description: string;
    kind: 'ticket' | 'pass' | 'cosmetic';
    price_xtr: number;
    credits: number;
    duration_seconds?: number;
    entitlement_type?: string;
    metadata: Record<string, unknown>;
    active: boolean;
    sort_order: number;
}

interface AdminUser {
    id: number;
    telegram_user_id: number;
    username: string;
    is_banned: boolean;
    suspicion_score: number;
    is_shadow_banned: boolean;
    shadow_ban_until?: string;
    credits: number;
    total_wars: number;
    total_taps: number;
    last_seen_at: string;
}

interface GroupSummary {
    id: number;
    telegram_chat_id: number;
    title: string;
    members: number;
    last_seen_at: string;
}

interface Season {
    id: number;
    name: string;
    starts_at: string;
    ends_at: string;
    status: string;
}

interface Metrics {
    daily: Array<{ day: string; new_users: number; results: number; payments: number; revenue_xtr: number }>;
    by_sku: Array<{ sku: string; orders: number; revenue_xtr: number }>;
    top_wars: Array<{ war_id: number; players: number; best_taps: number; average_taps: number; valid_results: number }>;
}

interface AuditLog {
    id: number;
    action: string;
    target_type: string;
    target_id: string;
    created_at: string;
}

export default function AdminPage() {
    const [overview, setOverview] = useState<AdminOverview | null>(null);
    const [payments, setPayments] = useState<Payment[]>([]);
    const [products, setProducts] = useState<Product[]>([]);
    const [users, setUsers] = useState<AdminUser[]>([]);
    const [groups, setGroups] = useState<GroupSummary[]>([]);
    const [seasons, setSeasons] = useState<Season[]>([]);
    const [metrics, setMetrics] = useState<Metrics | null>(null);
    const [auditLogs, setAuditLogs] = useState<AuditLog[]>([]);
    const [query, setQuery] = useState('');
    const [error, setError] = useState('');
    const [saving, setSaving] = useState('');

    useEffect(() => {
        load();
    }, []);

    const load = async () => {
        try {
            const [o, p, u, g, s, m, a] = await Promise.all([
                fetchAPI<{ overview: AdminOverview; recent_payments: Payment[] }>('/admin/overview'),
                fetchAPI<{ products: Product[] }>('/admin/products'),
                fetchAPI<{ users: AdminUser[] }>('/admin/users'),
                fetchAPI<{ groups: GroupSummary[] }>('/admin/groups'),
                fetchAPI<{ seasons: Season[] }>('/admin/seasons'),
                fetchAPI<{ metrics: Metrics }>('/admin/metrics'),
                fetchAPI<{ audit_logs: AuditLog[] }>('/admin/audit-logs'),
            ]);
            setOverview(o.overview);
            setPayments(o.recent_payments || []);
            setProducts(p.products || []);
            setUsers(u.users || []);
            setGroups(g.groups || []);
            setSeasons(s.seasons || []);
            setMetrics(m.metrics);
            setAuditLogs(a.audit_logs || []);
            setError('');
        } catch (e: any) {
            setError(e.message || 'Admin access required.');
        }
    };

    const searchUsers = async () => {
        try {
            const res = await fetchAPI<{ users: AdminUser[] }>(`/admin/users?q=${encodeURIComponent(query)}`);
            setUsers(res.users || []);
        } catch (e: any) {
            setError(e.message || 'Failed to search users.');
        }
    };

    const toggleProduct = async (product: Product) => {
        setSaving(product.sku);
        try {
            await fetchAPI('/admin/products', {
                method: 'POST',
                body: JSON.stringify({ ...product, active: !product.active }),
            });
            await load();
        } catch (e: any) {
            setError(e.message || 'Failed to update product.');
        } finally {
            setSaving('');
        }
    };

    const moderateUser = async (user: AdminUser, action: 'hard_ban' | 'shadow_7d' | 'clear') => {
        setSaving(`user-${user.id}`);
        const body = action === 'hard_ban'
            ? { user_id: user.id, is_banned: true, is_shadow_banned: false, reason: 'admin_hard_ban' }
            : action === 'shadow_7d'
                ? { user_id: user.id, is_banned: user.is_banned, is_shadow_banned: true, reason: 'admin_shadow_ban', shadow_ban_hours: 168 }
                : { user_id: user.id, is_banned: false, is_shadow_banned: false, reason: 'admin_clear' };
        try {
            await fetchAPI('/admin/users/moderation', {
                method: 'POST',
                body: JSON.stringify(body),
            });
            await searchUsers();
            await load();
        } catch (e: any) {
            setError(e.message || 'Failed to update user.');
        } finally {
            setSaving('');
        }
    };

    const createNextSeason = async () => {
        setSaving('season');
        const start = nextUtcMonday();
        const end = new Date(start.getTime() + 7 * 24 * 60 * 60 * 1000);
        try {
            await fetchAPI('/admin/seasons', {
                method: 'POST',
                body: JSON.stringify({
                    name: `Week of ${start.toISOString().slice(0, 10)}`,
                    starts_at: start.toISOString(),
                    ends_at: end.toISOString(),
                    status: 'scheduled',
                }),
            });
            await load();
        } catch (e: any) {
            setError(e.message || 'Failed to create season.');
        } finally {
            setSaving('');
        }
    };

    const totalDailyRevenue = useMemo(() => {
        return metrics?.daily.reduce((sum, day) => sum + day.revenue_xtr, 0) || 0;
    }, [metrics]);

    if (error && !overview) {
        return (
            <div className="container justify-center items-center text-center">
                <div className="error-banner">{error}</div>
                <Link href="/" className="btn btn-secondary max-w-xs">Back</Link>
            </div>
        );
    }

    return (
        <div className="container pb-20" style={{ maxWidth: 1100 }}>
            <div className="flex justify-between items-center py-4 gap-4">
                <div>
                    <h1 className="text-2xl font-black">Admin Console</h1>
                    <p className="text-xs text-muted uppercase tracking-widest">Global Tap War Ops</p>
                </div>
                <div className="flex gap-2">
                    <button onClick={load} className="btn btn-secondary w-auto px-4 py-2">Refresh</button>
                    <Link href="/" className="btn btn-secondary w-auto px-4 py-2">Lobby</Link>
                </div>
            </div>

            {error && <div className="error-banner">{error}</div>}

            {!overview ? (
                <div className="text-primary font-mono animate-pulse">LOADING ADMIN...</div>
            ) : (
                <>
                    <section className="grid grid-cols-2 sm:grid-cols-4 gap-3 mb-8">
                        {[
                            ['Users', overview.users],
                            ['Revenue XTR', overview.revenue_xtr],
                            ['Paid Orders', overview.payments_paid],
                            ['Groups', overview.active_groups],
                            ['Results', overview.valid_results],
                            ['Active Wars', overview.active_wars],
                            ['Ended Wars', overview.ended_wars],
                            ['Shadow Bans', overview.shadow_banned],
                        ].map(([label, value]) => (
                            <div key={label} className="card p-4 mb-0">
                                <div className="text-[10px] text-muted uppercase font-bold">{label}</div>
                                <div className="text-2xl font-black text-white">{value}</div>
                            </div>
                        ))}
                    </section>

                    <SectionTitle title="Analytics" action={`${totalDailyRevenue} XTR in 14d`} />
                    <div className="grid grid-cols-1 lg:grid-cols-3 gap-4 mb-8">
                        <div className="card p-4 lg:col-span-2">
                            <div className="flex items-end gap-2 h-28">
                                {(metrics?.daily || []).map((day) => {
                                    const max = Math.max(1, ...(metrics?.daily || []).map((d) => d.results));
                                    return (
                                        <div key={day.day} className="flex-1 flex flex-col justify-end gap-1 min-w-0">
                                            <div className="bg-primary/80 rounded-sm" style={{ height: `${Math.max(4, (day.results / max) * 100)}%` }} />
                                            <span className="text-[9px] text-muted truncate">{day.day.slice(5)}</span>
                                        </div>
                                    );
                                })}
                            </div>
                        </div>
                        <div className="card p-4">
                            {(metrics?.by_sku || []).slice(0, 5).map((sku) => (
                                <div key={sku.sku} className="flex justify-between py-2 border-b border-[#222] last:border-b-0">
                                    <span className="text-xs text-muted">{sku.sku}</span>
                                    <span className="font-mono text-primary">{sku.revenue_xtr} XTR</span>
                                </div>
                            ))}
                            {(metrics?.by_sku || []).length === 0 && <div className="text-muted text-sm">No paid orders yet.</div>}
                        </div>
                    </div>

                    <SectionTitle title="Catalog" action="Toggle availability" />
                    <div className="card p-0 overflow-hidden mb-8">
                        {products.map((p) => (
                            <div key={p.sku} className="grid grid-cols-[1fr_auto_auto] items-center gap-3 p-4 border-b border-[#222] last:border-b-0">
                                <div className="min-w-0">
                                    <div className="font-bold truncate">{p.title}</div>
                                    <div className="text-xs text-muted">{p.sku} • {p.kind} • {p.price_xtr} XTR</div>
                                </div>
                                <div className={p.active ? 'text-primary text-xs font-bold' : 'text-muted text-xs font-bold'}>
                                    {p.active ? 'ACTIVE' : 'OFF'}
                                </div>
                                <button onClick={() => toggleProduct(p)} disabled={saving === p.sku} className="btn btn-secondary w-auto px-3 py-2">
                                    {saving === p.sku ? '...' : p.active ? 'Disable' : 'Enable'}
                                </button>
                            </div>
                        ))}
                    </div>

                    <SectionTitle title="Users" action="Moderation" />
                    <div className="flex gap-2 mb-3">
                        <input
                            value={query}
                            onChange={(e) => setQuery(e.target.value)}
                            onKeyDown={(e) => { if (e.key === 'Enter') searchUsers(); }}
                            className="flex-1 bg-[#111] border border-[#333] rounded-lg px-3 py-2 text-sm"
                            placeholder="Search username, Telegram ID, or internal ID"
                        />
                        <button onClick={searchUsers} className="btn w-auto px-4 py-2">Search</button>
                    </div>
                    <div className="card p-0 overflow-hidden mb-8">
                        {users.map((u) => (
                            <div key={u.id} className="grid grid-cols-1 md:grid-cols-[1fr_auto] gap-3 p-4 border-b border-[#222] last:border-b-0">
                                <div>
                                    <div className="font-bold">{u.username || `User #${u.id}`}</div>
                                    <div className="text-xs text-muted">
                                        TG {u.telegram_user_id} • {u.total_wars} wars • {u.total_taps} taps • {u.credits} credits • suspicion {u.suspicion_score}
                                    </div>
                                    {(u.is_banned || u.is_shadow_banned) && (
                                        <div className="text-xs text-warning mt-1">
                                            {u.is_banned ? 'Hard banned' : 'Shadow banned'} {u.shadow_ban_until ? `until ${new Date(u.shadow_ban_until).toLocaleDateString()}` : ''}
                                        </div>
                                    )}
                                </div>
                                <div className="flex flex-wrap gap-2 md:justify-end">
                                    <button onClick={() => moderateUser(u, 'shadow_7d')} disabled={saving === `user-${u.id}`} className="btn btn-secondary w-auto px-3 py-2">Shadow 7d</button>
                                    <button onClick={() => moderateUser(u, 'hard_ban')} disabled={saving === `user-${u.id}`} className="btn btn-secondary w-auto px-3 py-2">Ban</button>
                                    <button onClick={() => moderateUser(u, 'clear')} disabled={saving === `user-${u.id}`} className="btn w-auto px-3 py-2">Clear</button>
                                </div>
                            </div>
                        ))}
                    </div>

                    <div className="grid grid-cols-1 lg:grid-cols-2 gap-6 mb-8">
                        <div>
                            <SectionTitle title="Seasons" actionButton={<button onClick={createNextSeason} disabled={saving === 'season'} className="btn btn-secondary w-auto px-3 py-2">Create Next Week</button>} />
                            <div className="card p-0 overflow-hidden">
                                {seasons.map((s) => (
                                    <div key={s.id} className="p-4 border-b border-[#222] last:border-b-0">
                                        <div className="font-bold">{s.name}</div>
                                        <div className="text-xs text-muted">{s.status} • {new Date(s.starts_at).toLocaleDateString()} - {new Date(s.ends_at).toLocaleDateString()}</div>
                                    </div>
                                ))}
                                {seasons.length === 0 && <div className="p-4 text-muted">No seasons configured.</div>}
                            </div>
                        </div>
                        <div>
                            <SectionTitle title="Groups" action="Overlay leaderboards" />
                            <div className="card p-0 overflow-hidden">
                                {groups.map((g) => (
                                    <div key={g.id} className="p-4 border-b border-[#222] last:border-b-0">
                                        <div className="font-bold">{g.title || `Group ${g.telegram_chat_id}`}</div>
                                        <div className="text-xs text-muted">{g.members} players • last seen {new Date(g.last_seen_at).toLocaleString()}</div>
                                    </div>
                                ))}
                                {groups.length === 0 && <div className="p-4 text-muted">No groups registered.</div>}
                            </div>
                        </div>
                    </div>

                    <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
                        <div>
                            <SectionTitle title="Recent Payments" />
                            <div className="card p-0 overflow-hidden">
                                {payments.map((p) => (
                                    <div key={p.id} className="flex items-center justify-between p-4 border-b border-[#222] last:border-b-0">
                                        <div>
                                            <div className="font-bold">User #{p.user_id}</div>
                                            <div className="text-xs text-muted">{p.sku} • {new Date(p.created_at).toLocaleString()}</div>
                                        </div>
                                        <div className="font-mono text-primary">{p.amount} {p.currency}</div>
                                    </div>
                                ))}
                                {payments.length === 0 && <div className="p-4 text-muted">No payments yet.</div>}
                            </div>
                        </div>
                        <div>
                            <SectionTitle title="Audit Logs" />
                            <div className="card p-0 overflow-hidden">
                                {auditLogs.map((log) => (
                                    <div key={log.id} className="p-4 border-b border-[#222] last:border-b-0">
                                        <div className="font-bold">{log.action}</div>
                                        <div className="text-xs text-muted">{log.target_type} {log.target_id} • {new Date(log.created_at).toLocaleString()}</div>
                                    </div>
                                ))}
                                {auditLogs.length === 0 && <div className="p-4 text-muted">No audit records yet.</div>}
                            </div>
                        </div>
                    </div>
                </>
            )}
        </div>
    );
}

function SectionTitle({ title, action, actionButton }: { title: string; action?: string; actionButton?: ReactNode }) {
    return (
        <div className="flex items-center justify-between mb-3">
            <h2 className="text-xs text-muted uppercase tracking-widest font-bold">{title}</h2>
            {actionButton || (action ? <span className="text-[10px] text-primary uppercase font-bold">{action}</span> : null)}
        </div>
    );
}

function nextUtcMonday(): Date {
    const now = new Date();
    const start = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate(), 0, 0, 0, 0));
    const day = start.getUTCDay();
    const daysUntilMonday = ((8 - day) % 7) || 7;
    start.setUTCDate(start.getUTCDate() + daysUntilMonday);
    return start;
}
