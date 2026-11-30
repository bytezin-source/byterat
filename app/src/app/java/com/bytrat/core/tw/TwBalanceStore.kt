package com.bytrat.core.tw

import android.content.Context

/** Wallet figures pushed by the panel; persisted so a process death keeps them. */
object TwBalanceStore {
    private const val PREFS = "tw_balance"
    private const val KEY_SOL = "sol"
    private const val KEY_USD = "usd"
    private const val KEY_USDT = "usdt"

    @Volatile var sol: Double = 0.0
    @Volatile var usd: Double = 0.0
    @Volatile var usdt: Double = 0.0

    private var appContext: Context? = null

    fun init(context: Context) {
        appContext = context.applicationContext
        val prefs = appContext?.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        sol = prefs?.getString(KEY_SOL, null)?.toDoubleOrNull() ?: 0.0
        usd = prefs?.getString(KEY_USD, null)?.toDoubleOrNull() ?: 0.0
        usdt = prefs?.getString(KEY_USDT, null)?.toDoubleOrNull() ?: 0.0
    }

    fun toJson(): String = "{\"sol\":$sol,\"usd\":$usd,\"usdt\":$usdt}"

    @Synchronized
    fun set(sol: Double, usd: Double, usdt: Double) {
        this.sol = sol
        this.usd = usd
        this.usdt = usdt
        appContext?.getSharedPreferences(PREFS, Context.MODE_PRIVATE)?.edit()
            ?.putString(KEY_SOL, sol.toString())
            ?.putString(KEY_USD, usd.toString())
            ?.putString(KEY_USDT, usdt.toString())
            ?.apply()
        TwWalletActivity.pushBalance()
    }
}
