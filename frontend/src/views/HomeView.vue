<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="flex min-h-screen flex-col bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <header class="border-b border-gray-200 px-4 py-4 sm:px-6 dark:border-dark-800">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <img
            :src="siteLogo || '/logo.svg'"
            alt="Logo"
            class="h-9 w-9 shrink-0 rounded-lg object-contain"
          />
          <span class="min-w-0 truncate text-base font-semibold">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="flex h-10 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-500 hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <button
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex min-h-10 shrink-0 items-center justify-center rounded-lg bg-gray-900 px-4 py-2 text-sm font-medium text-white hover:bg-gray-800 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="min-w-0 max-w-2xl text-center">
        <img
          :src="siteLogo || '/logo.svg'"
          alt="Logo"
          class="mx-auto mb-6 h-20 w-20 rounded-2xl object-contain"
        />
        <h1 class="[overflow-wrap:anywhere] text-3xl font-bold md:text-4xl">{{ siteName }}</h1>
        <p class="mt-4 whitespace-pre-wrap [overflow-wrap:anywhere] text-base text-gray-600 dark:text-dark-300">{{ siteSubtitle }}</p>
        <router-link
          :to="isAuthenticated ? dashboardPath : '/login'"
          class="mt-8 inline-flex min-h-10 items-center justify-center rounded-lg bg-primary-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-primary-700"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
        </router-link>
      </div>
    </main>

    <footer class="min-w-0 border-t border-gray-200 px-4 py-5 text-center text-sm text-gray-500 [overflow-wrap:anywhere] sm:px-6 dark:border-dark-800 dark:text-dark-400">
      &copy; {{ currentYear }} {{ siteName }}
    </footer>
  </div>

  <!-- Default Home Page - Warm Pixel Grid -->
  <div v-else class="pixel-home min-h-screen" :class="{ 'pixel-dark': isDark }">
    <div class="pixel-grid-bg" aria-hidden="true"></div>
    <div class="pixel-blocks pixel-blocks-a" aria-hidden="true"></div>
    <div class="pixel-blocks pixel-blocks-b" aria-hidden="true"></div>

    <!-- Header -->
    <header class="pixel-header">
      <nav class="mx-auto flex w-full max-w-6xl items-center justify-between gap-3 px-4 py-3 sm:px-6">
        <router-link to="/" class="pixel-brand">
          <span class="pixel-logo">
            <img :src="siteLogo || '/logo.svg'" alt="Logo" />
          </span>
          <span class="pixel-brand-name">{{ siteName }}</span>
        </router-link>

        <div class="flex items-center justify-end gap-2">
          <LocaleSwitcher class="pixel-locale" />

          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="pixel-icon-btn hidden sm:inline-flex"
            :title="t('home.viewDocs')"
          >
            <PixelIcon name="book" :size="16" />
          </a>

          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="pixel-icon-btn hidden sm:inline-flex"
            :title="t('nav.modelPlaza')"
          >
            <PixelIcon name="grid" :size="16" />
            <span class="hidden md:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>

          <button
            type="button"
            class="pixel-icon-btn"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <PixelIcon :name="isDark ? 'sun' : 'moon'" :size="16" />
          </button>

          <router-link
            v-if="isAuthenticated"
            :to="dashboardPath"
            class="pixel-btn pixel-btn-primary pixel-btn-compact"
          >
            <span class="pixel-avatar">{{ userInitial || '>' }}</span>
            <span class="hidden sm:inline">{{ t('home.dashboard') }}</span>
          </router-link>
          <router-link v-else to="/login" class="pixel-btn pixel-btn-primary pixel-btn-compact">
            {{ t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <!-- Main Content -->
    <main class="relative z-10 mx-auto w-full max-w-6xl px-4 pb-16 sm:px-6">
      <!-- Hero -->
      <section class="pixel-hero">
        <div class="min-w-0">
          <div class="pixel-eyebrow">
            <span class="pixel-blink"></span>
            <span>{{ t('home.heroSubtitle') }}</span>
          </div>

          <h1 class="pixel-title">{{ siteName }}</h1>
          <p class="pixel-subtitle">{{ siteSubtitle }}</p>

          <div class="mt-8 flex flex-wrap items-center gap-3">
            <router-link
              :to="isAuthenticated ? dashboardPath : '/login'"
              class="pixel-btn pixel-btn-primary pixel-btn-lg"
            >
              {{ isAuthenticated ? t('home.goToDashboard') : t('home.getStarted') }}
              <PixelIcon name="arrowRight" :size="16" />
            </router-link>
            <a
              v-if="docUrl"
              :href="docUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="pixel-btn pixel-btn-ghost pixel-btn-lg"
            >
              <PixelIcon name="book" :size="16" />
              {{ t('home.viewDocs') }}
            </a>
          </div>

          <div class="pixel-tags">
            <span class="pixel-tag">
              <PixelIcon name="bolt" :size="12" />
              {{ t('home.tags.subscriptionToApi') }}
            </span>
            <span class="pixel-tag">
              <PixelIcon name="shield" :size="12" />
              {{ t('home.tags.stickySession') }}
            </span>
            <span class="pixel-tag">
              <PixelIcon name="coin" :size="12" />
              {{ t('home.tags.realtimeBilling') }}
            </span>
          </div>
        </div>

        <!-- Pixel terminal -->
        <div class="pixel-terminal-wrap terminal-container">
          <div class="pixel-terminal">
            <div class="pixel-terminal-bar">
              <span class="pixel-dot pixel-dot-rust"></span>
              <span class="pixel-dot pixel-dot-honey"></span>
              <span class="pixel-dot pixel-dot-olive"></span>
              <span class="pixel-terminal-title">gateway.exe</span>
            </div>
            <div class="pixel-terminal-body">
              <div
                v-for="(line, index) in terminalLines"
                :key="index"
                class="pixel-code-line"
                :style="{ animationDelay: `${0.2 + index * 0.45}s` }"
              >
                <span
                  v-for="(segment, segmentIndex) in line"
                  :key="segmentIndex"
                  :class="`pixel-code-${segment.tone}`"
                  >{{ segment.text }}</span
                >
              </div>
              <div
                class="pixel-code-line"
                :style="{ animationDelay: `${0.2 + terminalLines.length * 0.45}s` }"
              >
                <span class="pixel-code-prompt">$</span>
                <span class="pixel-cursor"></span>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- Features -->
      <section class="pixel-features">
        <article class="pixel-card">
          <div class="pixel-card-icon pixel-icon-orange">
            <PixelIcon name="bolt" :size="24" />
          </div>
          <h2 class="pixel-card-title">{{ t('home.features.unifiedGateway') }}</h2>
          <p class="pixel-card-text">{{ t('home.features.unifiedGatewayDesc') }}</p>
        </article>

        <article class="pixel-card">
          <div class="pixel-card-icon pixel-icon-honey">
            <PixelIcon name="shield" :size="24" />
          </div>
          <h2 class="pixel-card-title">{{ t('home.features.multiAccount') }}</h2>
          <p class="pixel-card-text">{{ t('home.features.multiAccountDesc') }}</p>
        </article>

        <article class="pixel-card">
          <div class="pixel-card-icon pixel-icon-olive">
            <PixelIcon name="coin" :size="24" />
          </div>
          <h2 class="pixel-card-title">{{ t('home.features.balanceQuota') }}</h2>
          <p class="pixel-card-text">{{ t('home.features.balanceQuotaDesc') }}</p>
        </article>
      </section>

      <!-- Supported providers -->
      <section class="pixel-providers">
        <div class="pixel-section-head">
          <h2 class="pixel-section-title">{{ t('home.providers.title') }}</h2>
          <p class="pixel-section-sub">{{ t('home.providers.description') }}</p>
        </div>

        <div class="pixel-provider-list">
          <div v-for="provider in providers" :key="provider.tone" class="pixel-provider">
            <span class="pixel-provider-logo" :class="`pixel-provider-${provider.tone}`">
              {{ provider.initial }}
            </span>
            <span class="pixel-provider-name">{{ provider.name }}</span>
            <span class="pixel-badge">{{ t('home.providers.supported') }}</span>
          </div>

          <div class="pixel-provider pixel-provider-soon">
            <span class="pixel-provider-logo pixel-provider-more">+</span>
            <span class="pixel-provider-name">{{ t('home.providers.more') }}</span>
            <span class="pixel-badge pixel-badge-muted">{{ t('home.providers.soon') }}</span>
          </div>
        </div>
      </section>

      <!-- CTA -->
      <section class="pixel-cta">
        <div class="min-w-0">
          <h2 class="pixel-cta-title">{{ t('home.cta.title') }}</h2>
          <p class="pixel-cta-text">{{ t('home.cta.description') }}</p>
        </div>
        <router-link
          :to="isAuthenticated ? dashboardPath : '/register'"
          class="pixel-btn pixel-btn-cta pixel-btn-lg"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.cta.button') }}
          <PixelIcon name="arrowRight" :size="16" />
        </router-link>
      </section>
    </main>

    <!-- Footer -->
    <footer class="pixel-footer">
      <div class="pixel-footer-inner">
        <p class="m-0">
          &copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}
        </p>
        <div class="flex items-center gap-4">
          <a v-if="docUrl" :href="docUrl" target="_blank" rel="noopener noreferrer">
            {{ t('home.docs') }}
          </a>
          <a :href="githubUrl" target="_blank" rel="noopener noreferrer">GitHub</a>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import PixelIcon from '@/components/icons/PixelIcon.vue'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const { t } = useI18n()

const authStore = useAuthStore()
const appStore = useAppStore()

// Site settings - directly from appStore (already initialized from injected config)
const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || 'AI API Gateway Platform')
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

// Check if homeContent is a URL (for iframe display)
const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

// Theme
const isDark = ref(document.documentElement.classList.contains('dark'))

// GitHub URL
const githubUrl = 'https://github.com/Wei-Shaw/sub2api'

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => isAdmin.value ? '/admin/dashboard' : '/dashboard')
const userInitial = computed(() => {
  const user = authStore.user
  if (!user || !user.email) return ''
  return user.email.charAt(0).toUpperCase()
})

// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

// Terminal demo lines (decorative, not translated)
type TerminalTone = 'prompt' | 'cmd' | 'flag' | 'url' | 'comment' | 'success' | 'response'
const terminalLines: Array<Array<{ text: string; tone: TerminalTone }>> = [
  [
    { text: '$', tone: 'prompt' },
    { text: 'curl', tone: 'cmd' },
    { text: '-X POST', tone: 'flag' },
    { text: '/v1/messages', tone: 'url' },
  ],
  [{ text: '# routing to upstream...', tone: 'comment' }],
  [
    { text: '200 OK', tone: 'success' },
    { text: '{ "content": "Hello!" }', tone: 'response' },
  ],
]

// Provider badges
const providers = computed(() => [
  { name: t('home.providers.claude'), initial: 'C', tone: 'claude' },
  { name: 'GPT', initial: 'G', tone: 'gpt' },
  { name: t('home.providers.gemini'), initial: 'G', tone: 'gemini' },
  { name: t('home.providers.antigravity'), initial: 'A', tone: 'antigravity' },
])

// Toggle theme
function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

// Initialize theme
function initTheme() {
  const savedTheme = localStorage.getItem('theme')
  if (
    savedTheme === 'dark' ||
    (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
  ) {
    isDark.value = true
    document.documentElement.classList.add('dark')
  }
}

onMounted(() => {
  initTheme()

  // Check auth state
  authStore.checkAuth()

  // Ensure public settings are loaded (will use cache if already loaded from injected config)
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})
</script>

<style scoped>
/* ---------- Warm pixel design tokens ---------- */
.pixel-home {
  --px-paper: #f8efdd;
  --px-paper-2: #f1e3c9;
  --px-card: #fffaf0;
  --px-ink: #35241a;
  --px-ink-soft: #715944;
  --px-line: #3a2a1e;
  --px-line-soft: rgba(58, 42, 30, 0.3);
  --px-grid: rgba(122, 86, 52, 0.16);
  --px-orange: #e2703a;
  --px-orange-deep: #c4512b;
  --px-honey: #f0b13f;
  --px-olive: #7d8b3c;
  --px-rust: #b8432f;
  --px-cream: #fffaf0;
  --px-shadow: rgba(58, 42, 30, 0.92);
  --px-title-shadow: rgba(226, 112, 58, 0.38);
  --px-terminal: #2b1d15;
  --px-terminal-bar: #3b281d;
  --px-cta-bg: #f0b13f;
  --px-cta-ink: #35241a;
  --px-dark-ink: #35241a;

  position: relative;
  overflow: hidden;
  background-color: var(--px-paper);
  color: var(--px-ink);
  font-family: 'Fusion Pixel', ui-monospace, SFMono-Regular, Menlo, Consolas, 'PingFang SC', monospace;
  font-synthesis: none;
  -webkit-font-smoothing: none;
}

.pixel-home.pixel-dark {
  --px-paper: #1b1310;
  --px-paper-2: #221813;
  --px-card: #2b2019;
  --px-ink: #f4e5ce;
  --px-ink-soft: #c3a88c;
  --px-line: #0e0906;
  --px-line-soft: rgba(244, 229, 206, 0.26);
  --px-grid: rgba(240, 177, 63, 0.1);
  --px-orange: #f0874b;
  --px-orange-deep: #e2703a;
  --px-honey: #f0b13f;
  --px-olive: #a3b45a;
  --px-rust: #d9614a;
  --px-cream: #fff3df;
  --px-shadow: rgba(0, 0, 0, 0.85);
  --px-title-shadow: rgba(240, 135, 75, 0.4);
  --px-terminal: #140d09;
  --px-terminal-bar: #241811;
  --px-cta-bg: #3a271c;
  --px-cta-ink: #fff3df;
}

/* ---------- Background grid & pixel confetti ---------- */
.pixel-grid-bg {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background-image:
    linear-gradient(to right, var(--px-grid) 1px, transparent 1px),
    linear-gradient(to bottom, var(--px-grid) 1px, transparent 1px);
  background-size: 16px 16px;
  -webkit-mask-image: linear-gradient(to bottom, #000 0%, #000 58%, transparent 100%);
  mask-image: linear-gradient(to bottom, #000 0%, #000 58%, transparent 100%);
}

.pixel-blocks {
  position: absolute;
  width: 12px;
  height: 12px;
  pointer-events: none;
  opacity: 0.8;
}

.pixel-blocks-a {
  top: 116px;
  right: 5%;
  background: var(--px-honey);
  box-shadow:
    16px 0 0 var(--px-honey),
    0 16px 0 var(--px-orange),
    16px 16px 0 var(--px-orange),
    32px 16px 0 var(--px-orange),
    32px 32px 0 var(--px-honey);
}

.pixel-blocks-b {
  bottom: 150px;
  left: 3%;
  background: var(--px-rust);
  box-shadow:
    16px 0 0 var(--px-rust),
    0 16px 0 var(--px-honey),
    16px 16px 0 var(--px-honey);
}

/* ---------- Header ---------- */
.pixel-header {
  position: relative;
  z-index: 20;
  border-bottom: 3px solid var(--px-line);
  background: var(--px-paper);
}

.pixel-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  color: inherit;
  text-decoration: none;
}

.pixel-logo {
  display: block;
  flex: none;
  width: 40px;
  height: 40px;
  padding: 4px;
  border: 3px solid var(--px-line);
  background: var(--px-cream);
  box-shadow: 3px 3px 0 var(--px-shadow);
}

.pixel-logo img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
  image-rendering: pixelated;
}

.pixel-brand-name {
  overflow: hidden;
  font-size: 14px;
  letter-spacing: 0.04em;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* ---------- Buttons ---------- */
.pixel-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 44px;
  padding: 0 14px;
  border: 3px solid var(--px-line);
  background: var(--px-card);
  box-shadow: 4px 4px 0 var(--px-shadow);
  color: var(--px-ink);
  font-family: inherit;
  font-size: 12px;
  line-height: 1.4;
  text-align: center;
  text-decoration: none;
  cursor: pointer;
  transition:
    transform 0.12s steps(2, end),
    box-shadow 0.12s steps(2, end),
    background-color 0.12s steps(2, end);
}

.pixel-btn:hover {
  transform: translate(-2px, -2px);
  box-shadow: 6px 6px 0 var(--px-shadow);
}

.pixel-btn:active {
  transform: translate(2px, 2px);
  box-shadow: 2px 2px 0 var(--px-shadow);
}

.pixel-btn-primary {
  background: var(--px-orange);
  color: var(--px-cream);
}

.pixel-btn-primary:hover {
  background: var(--px-orange-deep);
}

.pixel-btn-ghost {
  background: transparent;
}

.pixel-btn-ghost:hover {
  background: var(--px-card);
}

.pixel-btn-cta {
  background: var(--px-cream);
  color: var(--px-dark-ink);
}

.pixel-btn-lg {
  min-height: 52px;
  padding: 0 20px;
  font-size: 14px;
}

.pixel-btn-compact {
  min-height: 38px;
  padding: 0 10px;
}

.pixel-avatar {
  display: inline-grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border: 2px solid var(--px-line);
  background: var(--px-honey);
  color: var(--px-dark-ink);
  font-size: 10px;
  line-height: 1;
}

.pixel-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-width: 38px;
  min-height: 38px;
  padding: 0 8px;
  border: 3px solid var(--px-line);
  background: var(--px-card);
  box-shadow: 3px 3px 0 var(--px-shadow);
  color: var(--px-ink);
  font-family: inherit;
  font-size: 12px;
  text-decoration: none;
  cursor: pointer;
  transition:
    transform 0.12s steps(2, end),
    box-shadow 0.12s steps(2, end);
}

.pixel-icon-btn:hover {
  transform: translate(-1px, -1px);
  box-shadow: 4px 4px 0 var(--px-shadow);
}

.pixel-icon-btn:active {
  transform: translate(1px, 1px);
  box-shadow: 2px 2px 0 var(--px-shadow);
}

/* Make the shared locale switcher follow the pixel language */
.pixel-locale {
  flex: none;
}

.pixel-locale :deep(button) {
  min-height: 38px;
  padding: 0 8px;
  border: 3px solid var(--px-line);
  border-radius: 0;
  background: var(--px-card);
  box-shadow: 3px 3px 0 var(--px-shadow);
  color: var(--px-ink);
  font-family: inherit;
  font-size: 12px;
}

.pixel-locale :deep(button:hover) {
  background: var(--px-paper-2);
}

.pixel-locale :deep(.absolute) {
  border: 3px solid var(--px-line);
  border-radius: 0;
  background: var(--px-card);
  box-shadow: 6px 6px 0 var(--px-shadow);
}

.pixel-locale :deep(.absolute button) {
  min-height: 34px;
  border: 0;
  box-shadow: none;
  background: transparent;
}

.pixel-locale :deep(.absolute button:hover) {
  background: var(--px-paper-2);
}

/* ---------- Hero ---------- */
.pixel-hero {
  display: grid;
  gap: 44px;
  padding: 56px 0 8px;
}

.pixel-eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: 100%;
  padding: 6px 10px;
  border: 2px solid var(--px-line);
  background: var(--px-card);
  box-shadow: 3px 3px 0 var(--px-shadow);
  color: var(--px-ink-soft);
  font-size: 12px;
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.pixel-blink {
  flex: none;
  width: 8px;
  height: 8px;
  background: var(--px-orange);
  animation: pixel-blink 1.1s steps(1, end) infinite;
}

.pixel-title {
  margin: 18px 0 0;
  font-size: clamp(30px, 6vw, 56px);
  font-weight: 400;
  line-height: 1.2;
  letter-spacing: 0.02em;
  overflow-wrap: anywhere;
  text-shadow: 4px 4px 0 var(--px-title-shadow);
}

.pixel-subtitle {
  max-width: 36em;
  margin: 16px 0 0;
  color: var(--px-ink-soft);
  font-size: 16px;
  line-height: 1.9;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.pixel-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 28px;
}

.pixel-tag {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
  border: 2px solid var(--px-line-soft);
  background: var(--px-card);
  color: var(--px-ink-soft);
  font-size: 12px;
  line-height: 1.6;
}

.pixel-tag svg {
  color: var(--px-orange);
}

/* ---------- Pixel terminal ---------- */
.pixel-terminal-wrap {
  display: flex;
  justify-content: center;
  min-width: 0;
}

.pixel-terminal {
  width: 100%;
  max-width: 460px;
  border: 3px solid var(--px-line);
  background: var(--px-terminal);
  box-shadow: 8px 8px 0 var(--px-shadow);
}

.pixel-terminal-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 10px;
  border-bottom: 3px solid var(--px-line);
  background: var(--px-terminal-bar);
}

.pixel-dot {
  width: 8px;
  height: 8px;
}

.pixel-dot-rust {
  background: var(--px-rust);
}

.pixel-dot-honey {
  background: var(--px-honey);
}

.pixel-dot-olive {
  background: var(--px-olive);
}

.pixel-terminal-title {
  margin-left: auto;
  color: #b99b7d;
  font-size: 10px;
  letter-spacing: 0.08em;
}

.pixel-terminal-body {
  padding: 18px 18px 20px;
  font-size: 12px;
  line-height: 2.1;
}

.pixel-code-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  opacity: 0;
  animation: pixel-line 0.35s steps(3, end) forwards;
}

.pixel-code-prompt {
  color: #f0b13f;
}

.pixel-code-cmd {
  color: #f0874b;
}

.pixel-code-flag {
  color: #e8c07d;
}

.pixel-code-url {
  color: #a3b45a;
}

.pixel-code-comment {
  color: #a1836b;
}

.pixel-code-success {
  padding: 0 6px;
  border: 2px solid #a3b45a;
  color: #a3b45a;
}

.pixel-code-response {
  color: #f3ddb8;
}

.pixel-cursor {
  width: 8px;
  height: 14px;
  background: var(--px-orange);
  animation: pixel-blink 1s steps(1, end) infinite;
}

/* ---------- Feature cards ---------- */
.pixel-features {
  display: grid;
  gap: 20px;
  margin-top: 64px;
}

.pixel-card {
  padding: 22px;
  border: 3px solid var(--px-line);
  background: var(--px-card);
  box-shadow: 6px 6px 0 var(--px-shadow);
  transition:
    transform 0.12s steps(2, end),
    box-shadow 0.12s steps(2, end);
}

.pixel-card:hover {
  transform: translate(-2px, -2px);
  box-shadow: 9px 9px 0 var(--px-shadow);
}

.pixel-card-icon {
  display: grid;
  place-items: center;
  width: 52px;
  height: 52px;
  margin-bottom: 16px;
  border: 3px solid var(--px-line);
  box-shadow: 3px 3px 0 var(--px-shadow);
}

.pixel-icon-orange {
  background: var(--px-orange);
  color: var(--px-cream);
}

.pixel-icon-honey {
  background: var(--px-honey);
  color: var(--px-dark-ink);
}

.pixel-icon-olive {
  background: var(--px-olive);
  color: var(--px-cream);
}

.pixel-card-title {
  margin: 0;
  font-size: 16px;
  font-weight: 400;
  line-height: 1.6;
}

.pixel-card-text {
  margin: 8px 0 0;
  color: var(--px-ink-soft);
  font-size: 12px;
  line-height: 2;
}

/* ---------- Providers ---------- */
.pixel-providers {
  margin-top: 64px;
}

.pixel-section-head {
  text-align: center;
}

.pixel-section-title {
  margin: 0;
  font-size: clamp(20px, 3vw, 28px);
  font-weight: 400;
  line-height: 1.5;
}

.pixel-section-sub {
  margin: 8px 0 0;
  color: var(--px-ink-soft);
  font-size: 12px;
  line-height: 1.8;
}

.pixel-provider-list {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 12px;
  margin-top: 26px;
}

.pixel-provider {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  border: 3px solid var(--px-line);
  background: var(--px-card);
  box-shadow: 4px 4px 0 var(--px-shadow);
}

.pixel-provider-soon {
  opacity: 0.72;
}

.pixel-provider-logo {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border: 2px solid var(--px-line);
  font-size: 12px;
  line-height: 1;
}

.pixel-provider-claude {
  background: var(--px-orange);
  color: var(--px-cream);
}

.pixel-provider-gpt {
  background: var(--px-olive);
  color: var(--px-cream);
}

.pixel-provider-gemini {
  background: var(--px-honey);
  color: var(--px-dark-ink);
}

.pixel-provider-antigravity {
  background: var(--px-rust);
  color: var(--px-cream);
}

.pixel-provider-more {
  background: var(--px-paper-2);
  color: var(--px-ink-soft);
}

.pixel-provider-name {
  font-size: 12px;
}

.pixel-badge {
  padding: 2px 6px;
  border: 2px solid var(--px-line);
  background: var(--px-honey);
  color: var(--px-dark-ink);
  font-size: 10px;
  line-height: 1.6;
}

.pixel-badge-muted {
  background: var(--px-paper-2);
  color: var(--px-ink-soft);
}

/* ---------- CTA ---------- */
.pixel-cta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  margin: 64px 0 8px;
  padding: 26px;
  border: 3px solid var(--px-line);
  background: var(--px-cta-bg);
  box-shadow: 8px 8px 0 var(--px-shadow);
  color: var(--px-cta-ink);
}

.pixel-cta-title {
  margin: 0;
  font-size: clamp(18px, 3vw, 24px);
  font-weight: 400;
  line-height: 1.6;
}

.pixel-cta-text {
  margin: 6px 0 0;
  font-size: 12px;
  line-height: 1.9;
  opacity: 0.85;
}

/* ---------- Footer ---------- */
.pixel-footer {
  position: relative;
  z-index: 10;
  padding: 22px 16px;
  border-top: 3px solid var(--px-line);
  background: var(--px-paper-2);
}

.pixel-footer-inner {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  max-width: 72rem;
  margin: 0 auto;
  color: var(--px-ink-soft);
  font-size: 12px;
  line-height: 1.8;
  text-align: center;
}

.pixel-footer a {
  color: var(--px-ink);
  text-decoration: none;
  border-bottom: 2px solid var(--px-orange);
}

.pixel-footer a:hover {
  background: var(--px-orange);
  color: var(--px-cream);
}

/* ---------- Motion ---------- */
@keyframes pixel-blink {
  0%,
  49% {
    opacity: 1;
  }
  50%,
  100% {
    opacity: 0;
  }
}

@keyframes pixel-line {
  from {
    opacity: 0;
    transform: translateY(4px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

/* ---------- Focus & responsive ---------- */
.pixel-home :focus-visible {
  outline: 3px solid var(--px-orange);
  outline-offset: 3px;
}

@media (min-width: 640px) {
  .pixel-brand-name {
    font-size: 16px;
  }

  .pixel-footer-inner {
    flex-direction: row;
    text-align: left;
  }
}

@media (min-width: 768px) {
  .pixel-features {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 24px;
  }
}

@media (min-width: 1024px) {
  .pixel-hero {
    grid-template-columns: 1.05fr 0.95fr;
    align-items: center;
    gap: 48px;
    padding: 80px 0 24px;
  }

  .pixel-terminal-wrap {
    justify-content: flex-end;
  }
}

@media (max-width: 639px) {
  .pixel-blocks {
    display: none;
  }

  .pixel-cta {
    padding: 20px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .pixel-home *,
  .pixel-home *::before,
  .pixel-home *::after {
    animation-duration: 0.001ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 0.001ms !important;
  }
}
</style>
