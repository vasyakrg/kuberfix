import { useCallback, useEffect, useId, useRef, useState } from "react";
import type { KeyboardEvent } from "react";
import { Link, NavLink, Outlet, useLocation, useNavigate } from "react-router-dom";
import {
  Activity,
  Boxes,
  Check,
  ChevronDown,
  LockKeyhole,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  Server,
  Sparkles,
  TriangleAlert,
} from "lucide-react";
import { fetchAIStatus } from "../api/client";
import type { AIStatus, ClusterContext, ContextId, ContextSummary, Snapshot } from "../api/types";
import { cn, healthLabel, syncLabel } from "../lib/format";
import type { ShellContext } from "../lib/shell";
import { useInvestigation } from "../lib/useInvestigation";
import { AIDrawer } from "./AIDrawer";

const NAV_ITEMS = [
  { slug: "overview", label: "Обзор", icon: Activity },
  { slug: "workloads", label: "Workloads", icon: Boxes },
  { slug: "traffic", label: "Трафик", icon: Network },
  { slug: "problems", label: "Проблемы", icon: TriangleAlert },
];

const SIDEBAR_STORAGE_KEY = "kuberfix.sidebar-collapsed";

function readSidebarCollapsed() {
  try {
    return window.localStorage.getItem(SIDEBAR_STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

function BrandMark() {
  return (
    <svg className="brand__mark" viewBox="0 0 40 40" role="img" aria-label="Kuberfix">
      <circle cx="20" cy="20" r="17.25" fill="none" stroke="currentColor" strokeOpacity="0.22" />
      <circle cx="20" cy="20" r="17.25" fill="none" stroke="url(#brand-ring)" strokeWidth="1.3" strokeDasharray="38 70" strokeLinecap="round" />
      <path d="M14.2 10.5V29.5" stroke="#e3f5f1" strokeWidth="2.2" strokeLinecap="round" />
      <path d="M27 11.4L15.8 20L27 28.6" fill="none" stroke="url(#brand-k)" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="28.5" cy="11.2" r="2.1" fill="#6ceab3" />
      <circle cx="28.5" cy="28.8" r="1.5" fill="#58a8ff" />
      <defs>
        <linearGradient id="brand-ring" x1="0" y1="0" x2="1" y2="1">
          <stop stopColor="#5dd8ff" />
          <stop offset="1" stopColor="#6ceab3" />
        </linearGradient>
        <linearGradient id="brand-k" x1="0" y1="0" x2="1" y2="1">
          <stop stopColor="#5dd8ff" />
          <stop offset="1" stopColor="#6ceab3" />
        </linearGradient>
      </defs>
    </svg>
  );
}

interface AppShellProps {
  context: ClusterContext;
  contexts: ContextSummary[];
  snapshot: Snapshot;
  onRefresh: () => Promise<void>;
}

export function AppShell({ context, contexts, snapshot, onRefresh }: AppShellProps) {
  const location = useLocation();
  const navigate = useNavigate();
  const [sidebarCollapsed, setSidebarCollapsed] = useState(readSidebarCollapsed);
  const [aiStatus, setAIStatus] = useState<AIStatus | null>(null);
  const investigation = useInvestigation(context.id, aiStatus);

  useEffect(() => {
    const controller = new AbortController();
    fetchAIStatus(controller.signal)
      .then((status) => {
        if (!controller.signal.aborted) setAIStatus(status);
      })
      .catch(() => {
        if (!controller.signal.aborted) setAIStatus(null);
      });
    return () => controller.abort();
  }, []);

  const switchContext = useCallback(
    (contextId: ContextId) => {
      const page = location.pathname.split("/")[3] ?? "overview";
      navigate("/c/" + encodeURIComponent(contextId) + "/" + page);
    },
    [location.pathname, navigate],
  );

  useEffect(() => {
    window.scrollTo({ top: 0, behavior: "auto" });
  }, [location.pathname]);

  useEffect(() => {
    investigation.close();
  }, [context.id, investigation.close]);

  useEffect(() => {
    try {
      window.localStorage.setItem(SIDEBAR_STORAGE_KEY, sidebarCollapsed ? "1" : "0");
    } catch {
      // localStorage can be unavailable in private mode; the toggle still works.
    }
  }, [sidebarCollapsed]);

  const toggleSidebar = useCallback(() => setSidebarCollapsed((value) => !value), []);
  const outletContext: ShellContext = { context, snapshot, onRefresh, onInvestigate: investigation.open };

  return (
    <div className={cn("app", sidebarCollapsed && "app--sidebar-collapsed")}>
      <div className="app__atmosphere" aria-hidden="true" />
      <Sidebar context={context} collapsed={sidebarCollapsed} onToggle={toggleSidebar} aiStatus={aiStatus} />
      <div className="app__body">
        <Topbar
          context={context}
          contexts={contexts}
          snapshot={snapshot}
          onSwitch={switchContext}
          onRefresh={onRefresh}
          onAskAI={investigation.openGeneral}
        />
        <main className="page" key={context.id}>
          <Outlet context={outletContext} />
        </main>
      </div>
      {investigation.isOpen ? (
        <AIDrawer
          key={investigation.issue?.id ?? "cluster"}
          issue={investigation.issue}
          contextName={context.name}
          messages={investigation.messages}
          pending={investigation.pending}
          error={investigation.error}
          aiStatus={aiStatus}
          onClose={investigation.close}
          onSend={investigation.send}
          onRetry={investigation.retry}
        />
      ) : null}
    </div>
  );
}

function Sidebar({
  context,
  collapsed,
  onToggle,
  aiStatus,
}: {
  context: ClusterContext;
  collapsed: boolean;
  onToggle: () => void;
  aiStatus: AIStatus | null;
}) {
  const base = "/c/" + encodeURIComponent(context.id);
  return (
    <aside className={cn("sidebar", collapsed && "sidebar--collapsed")} id="app-sidebar">
      <Link className="brand" to={base + "/overview"} aria-label="Kuberfix — обзор">
        <BrandMark />
        <span className="brand__copy">
          <span className="brand__name">Kuberfix</span>
          <span className="brand__sub">k8s field console</span>
        </span>
      </Link>

      <button
        className="sidebar__toggle"
        type="button"
        onClick={onToggle}
        aria-label={collapsed ? "Развернуть боковое меню" : "Свернуть боковое меню"}
        aria-controls="app-sidebar"
        aria-expanded={!collapsed}
        title={collapsed ? "Развернуть меню" : "Свернуть меню"}
      >
        {collapsed ? (
          <PanelLeftOpen size={17} strokeWidth={1.7} aria-hidden="true" />
        ) : (
          <PanelLeftClose size={17} strokeWidth={1.7} aria-hidden="true" />
        )}
      </button>

      <div className="sidebar__nav">
        <div className="sidebar__label">Наблюдение</div>
        <nav aria-label="Основная навигация">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            return (
              <NavLink
                className={({ isActive }) => cn("nav-item", isActive && "nav-item--active")}
                key={item.slug}
                to={base + "/" + item.slug}
                title={item.label}
                aria-label={item.label}
              >
                <Icon size={17} strokeWidth={1.7} aria-hidden="true" />
                <span>{item.label}</span>
                <i className="nav-item__tick" aria-hidden="true" />
              </NavLink>
            );
          })}
        </nav>
      </div>

      <div className="sidebar__spacer" />

      <ProviderCard status={aiStatus} />

      <div className="sidebar__foot">
        <LockKeyhole size={13} aria-hidden="true" />
        <span>локально · loopback</span>
      </div>
    </aside>
  );
}

function ProviderCard({ status }: { status: AIStatus | null }) {
  const configured = status?.configured === true;
  const provider = status?.provider || "—";
  const model = status?.model || "—";
  const mode = status === null ? "проверка" : configured ? "готов" : "не настроен";
  const title =
    status === null
      ? "Не удалось проверить статус ИИ-провайдера"
      : configured
        ? "ИИ-разбор: " + provider + " / " + model
        : "ИИ-разбор не настроен" + (status.detail ? ": " + status.detail : "");
  return (
    <div className="provider" title={title} role="group" aria-label={"ИИ-провайдер: " + mode}>
      <div className="provider__compact" aria-hidden="true">
        <span className={cn("status-dot", configured ? "status-dot--healthy" : "status-dot--neutral")} />
        <Sparkles size={14} />
      </div>
      <div className="provider__label">
        <Sparkles size={12} aria-hidden="true" />
        ИИ-провайдер
      </div>
      <div className="provider__name">
        <span className={cn("status-dot", configured ? "status-dot--healthy" : "status-dot--neutral")} aria-hidden="true" />
        {provider}
      </div>
      <div className="provider__model">{model}</div>
      <span className={cn("provider__mode", !configured && "provider__mode--off")}>{mode}</span>
    </div>
  );
}

interface TopbarProps {
  context: ClusterContext;
  contexts: ContextSummary[];
  snapshot: Snapshot;
  onSwitch: (id: ContextId) => void;
  onRefresh: () => Promise<void>;
  onAskAI: () => void;
}

function Topbar({ context, contexts, snapshot, onSwitch, onRefresh, onAskAI }: TopbarProps) {
  return (
    <header className="topbar">
      <ContextSwitcher context={context} contexts={contexts} onSwitch={onSwitch} />
      <div className="topbar__right">
        <button
          className="ai-launch"
          type="button"
          onClick={onAskAI}
          aria-label="Спросить ИИ о кластере"
          title="Спросить ИИ о кластере"
        >
          <Sparkles size={14} aria-hidden="true" />
          <span className="ai-launch__label">Спросить ИИ</span>
        </button>
        <span className="source-pill" title="Данные получены из Kubernetes API">Kubernetes API</span>
        <SyncStatus updatedAt={snapshot.generatedAt} onRefresh={onRefresh} />
      </div>
    </header>
  );
}

function SyncStatus({ updatedAt, onRefresh }: { updatedAt: string; onRefresh: () => Promise<void> }) {
  const [elapsed, setElapsed] = useState(0);
  const [syncing, setSyncing] = useState(false);

  useEffect(() => {
    const generated = Date.parse(updatedAt);
    const tick = () => setElapsed(Number.isNaN(generated) ? 0 : Math.max(0, Math.floor((Date.now() - generated) / 1000)));
    tick();
    const interval = window.setInterval(tick, 1000);
    return () => window.clearInterval(interval);
  }, [updatedAt]);

  const refresh = async () => {
    setSyncing(true);
    try {
      await onRefresh();
    } finally {
      setSyncing(false);
    }
  };

  return (
    <div className="sync">
      <span className="sync__label">обновлено</span>
      <span className="sync__value">{syncLabel(elapsed)}</span>
      <button
        className={cn("icon-button sync__button", syncing && "is-syncing")}
        type="button"
        onClick={() => void refresh()}
        aria-label="Обновить данные"
        title="Обновить данные"
      >
        <RefreshCw size={15} aria-hidden="true" />
      </button>
    </div>
  );
}

interface ContextSwitcherProps {
  context: ClusterContext;
  contexts: ContextSummary[];
  onSwitch: (id: ContextId) => void;
}

function ContextSwitcher({ context, contexts, onSwitch }: ContextSwitcherProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const menuId = useId();

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: PointerEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", onPointerDown);
    return () => document.removeEventListener("pointerdown", onPointerDown);
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const current = menuRef.current?.querySelector<HTMLButtonElement>('[aria-checked="true"]');
    (current ?? menuRef.current?.querySelector<HTMLButtonElement>('[role="menuitemradio"]'))?.focus();
  }, [open]);

  const closeMenu = () => {
    setOpen(false);
    triggerRef.current?.focus();
  };

  const onMenuKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Escape") {
      event.preventDefault();
      closeMenu();
      return;
    }
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
    event.preventDefault();
    const items = Array.from(menuRef.current?.querySelectorAll<HTMLButtonElement>('[role="menuitemradio"]') ?? []);
    if (items.length === 0) return;
    const index = items.indexOf(document.activeElement as HTMLButtonElement);
    const nextIndex = event.key === "ArrowDown" ? (index + 1 + items.length) % items.length : (index - 1 + items.length) % items.length;
    items[nextIndex]?.focus();
  };

  return (
    <div className="ctx-switch" ref={rootRef}>
      <button
        className="ctx-trigger"
        type="button"
        ref={triggerRef}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={menuId}
        onClick={() => setOpen((value) => !value)}
      >
        <span className={cn("ctx-trigger__icon", "ctx-trigger__icon--" + context.health)}>
          <Server size={16} strokeWidth={1.7} aria-hidden="true" />
        </span>
        <span className="ctx-trigger__copy">
          <span className="ctx-trigger__label">Контекст</span>
          <span className="ctx-trigger__name">{context.name}</span>
        </span>
        <span className="ctx-trigger__meta">
          <span className={cn("status-dot", "status-dot--" + context.health)} aria-hidden="true" />
          {healthLabel(context.health)}
        </span>
        <span className="ctx-trigger__nodes">{context.nodesReady}/{context.nodesTotal} узлов</span>
        <ChevronDown className={cn("ctx-trigger__chevron", open && "is-open")} size={16} aria-hidden="true" />
      </button>

      {open ? (
        <div className="ctx-menu" role="menu" id={menuId} aria-label="Контексты kubeconfig" ref={menuRef} onKeyDown={onMenuKeyDown}>
          <div className="ctx-menu__head">
            <span>kubeconfig</span>
            <span>{contexts.length} в списке</span>
          </div>
          {contexts.map((item) => {
            const selected = item.id === context.id;
            return (
              <button
                className={cn("ctx-menu__item", selected && "is-selected")}
                key={item.id}
                type="button"
                role="menuitemradio"
                aria-checked={selected}
                onClick={() => {
                  setOpen(false);
                  if (!selected) onSwitch(item.id);
                }}
              >
                <span className={cn("ctx-menu__mark", selected && "ctx-menu__mark--" + context.health)} aria-hidden="true" />
                <span className="ctx-menu__copy">
                  <span className="ctx-menu__name">{item.name}</span>
                  <span className="ctx-menu__cluster">{item.cluster} · {item.region}</span>
                </span>
                {selected ? (
                  <Check className="ctx-menu__check" size={15} aria-hidden="true" />
                ) : (
                  <span aria-hidden="true" />
                )}
              </button>
            );
          })}
          <div className="ctx-menu__foot">
            <LockKeyhole size={12} aria-hidden="true" />
            Локально, из вашего kubeconfig
          </div>
        </div>
      ) : null}
    </div>
  );
}
