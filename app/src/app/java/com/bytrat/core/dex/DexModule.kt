package com.bytrat.core.dex

import android.content.Context

/** Contract for dynamically loaded DEX modules.
 * Each module must have a class com.bytrat.core.module.MainModule,
 * implementing this interface with a no-argument constructor. */
interface DexModule {
    /** Performs the module's task. Returns the result string or null = "ok". */
    fun execute(context: Context): String?
}
