'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';

export default function DebugPage() {
    const [initData, setInitData] = useState('');
    const [message, setMessage] = useState('');

    useEffect(() => {
        const stored = localStorage.getItem('debug_initData');
        if (stored) setInitData(stored);
    }, []);

    const showMessage = (msg: string) => {
        setMessage(msg);
        setTimeout(() => setMessage(''), 2000);
    };

    const save = () => {
        localStorage.setItem('debug_initData', initData);
        showMessage('Saved!');
    };

    const clear = () => {
        localStorage.removeItem('debug_initData');
        setInitData('');
        showMessage('Cleared!');
    };

    return (
        <div className="container">
            <div className="mb-4">
                <Link href="/" className="text-primary text-sm">← Back to Lobby</Link>
            </div>

            <h1 className="text-2xl font-bold mb-4">Debug Auth</h1>
            <p className="mb-4 text-muted text-sm">
                Paste your Telegram `initData` string here to simulate being inside the Telegram WebApp.
            </p>

            <textarea
                className="w-full h-32 bg-[#161b22] border border-[#30363d] text-[#c9d1d9] p-3 rounded mb-4 font-mono text-xs focus:border-primary outline-none"
                value={initData}
                onChange={(e) => setInitData(e.target.value)}
                placeholder="query_id=...&user=...&hash=..."
            />

            <div className="flex items-center gap-4">
                <button onClick={save} className="btn w-auto">Save</button>
                <button onClick={clear} className="btn btn-secondary w-auto">Clear</button>

                {message && (
                    <span className={`text-sm font-bold ${message === 'Cleared!' ? 'text-red-400' : 'text-green-500'}`}>
                        {message}
                    </span>
                )}
            </div>
        </div>
    );
}
