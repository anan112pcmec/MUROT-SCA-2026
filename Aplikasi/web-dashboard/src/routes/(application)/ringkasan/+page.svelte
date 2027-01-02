<script lang="ts">
  import type { PageProps } from './$types';
  import { RingkasanPageState } from './state.svelte';
  import { MediaChat, MessagesChat, UsersDataState } from '#lib/state/global.svelte.ts';
  import { ModelsEnums } from '#lib/models/enums.ts';

  type BubbleStyle = {
    background: string;
    border: string;
    color: string;
    metadataColor: string;
  };

  type ChatMessage = (typeof messages)[number];
  type ChatEntity = (typeof entities)[number];
  type ChatMedia = NonNullable<typeof MediaChat.medias>[string] | null;

  type PreparedMessage = {
    message: ChatMessage;
    media: ChatMedia;
    hasText: boolean;
    hasMedia: boolean;
    ts: number;
    seen: boolean;
    msgWeight: number;
    colorScore: number;
  };

  type ChatBucket = {
    key: string;
    roomParam: string;
    entity: ChatEntity | null;
    name: string;
    relation: string;
    category: string;
    isGroup: boolean;
    messageCount: number;
    unseenCount: number;
    unseenWeight: number;
    seenWeight: number;
    unseenUrgentCount: number;
    hasAnyUrgent: boolean;
    maxColorScore: number;
    latestTs: number;
    latestContent: PreparedMessage | null;
    latestUnseen: PreparedMessage | null;
    latestUnseenUrgent: PreparedMessage | null;
  };

  const MAX_SUMMARY_CHATS = 20;
  const AVATAR_PALETTE = ['#008069', '#1f7aec', '#8b5cf6', '#d97706', '#db2777', '#0f766e'];

  const DEFAULT_INCOMING_BUBBLE: BubbleStyle = {
    background: '#ffffff',
    border: '#dde3df',
    color: '#111b21',
    metadataColor: '#667781',
  };

  const DEFAULT_OUTGOING_BUBBLE: BubbleStyle = {
    background: '#d9fdd3',
    border: '#b5e4b0',
    color: '#111b21',
    metadataColor: '#4a6b48',
  };

  const URGENT_BUBBLE: BubbleStyle = {
    background: '#fee2e2',
    border: '#b91c1c',
    color: '#2f3732',
    metadataColor: '#7f1d1d',
  };

  const SCORE_STYLES: Record<number, BubbleStyle> = {
    1: { background: '#ffffff', border: '#d1d7db', color: '#111b21', metadataColor: '#667781' },
    2: { background: '#f4fbf6', border: '#bbf7d0', color: '#14532d', metadataColor: '#166534' },
    3: { background: '#ecfdf3', border: '#86efac', color: '#14532d', metadataColor: '#166534' },
    4: { background: '#e3fae9', border: '#6ee7b7', color: '#14532d', metadataColor: '#166534' },
    5: { background: '#d9fdd3', border: '#4ade80', color: '#111b21', metadataColor: '#166534' },
    6: { background: '#cbf8c5', border: '#22c55e', color: '#111b21', metadataColor: '#14532d' },
    7: { background: '#bbf7d0', border: '#16a34a', color: '#052e16', metadataColor: '#14532d' },
    8: { background: '#a7f3d0', border: '#059669', color: '#052e16', metadataColor: '#065f46' },
    9: { background: '#99f6e4', border: '#0f766e', color: '#042f2e', metadataColor: '#115e59' },
    10: { background: '#dcfce7', border: '#008069', color: '#052e16', metadataColor: '#008069' },
  };

  const CHAT_TYPE_LABELS: Record<string, string> = {
    [ModelsEnums.ChatCurhat]: 'Curhat',
    [ModelsEnums.ChatBiasa]: 'Obrolan biasa',
    [ModelsEnums.ChatPekerjaan]: 'Pekerjaan',
    [ModelsEnums.ChatProductive]: 'Produktif',
    [ModelsEnums.ChatTransaksional]: 'Transaksional',
    [ModelsEnums.ChatAncaman]: 'Ancaman',
    [ModelsEnums.ChatSpam]: 'Spam',
  };

  let { data }: PageProps = $props();
  const pageState = new RingkasanPageState();

  // Read-only consumption dari global state
  const entities = $derived(Object.values(UsersDataState.ce ?? {}));
  const messages = $derived(Object.values(MessagesChat.messages ?? {}));
  const transactions = $derived(Object.values(UsersDataState.t ?? {}));
  const scheduledChats = $derived(Object.values(UsersDataState.sc ?? {}));

  const relationWeightMap = $derived.by(() => {
    const map = new Map<string, number | null>();
    for (const item of Object.values(UsersDataState.uprt ?? {})) {
      if (item.relation_type && !map.has(item.relation_type)) {
        map.set(item.relation_type, normalizeWeight(item.weight));
      }
    }
    return map;
  });

  const chatTypeWeightMap = $derived.by(() => {
    const map = new Map<string, number | null>();
    for (const item of Object.values(UsersDataState.upct ?? {})) {
      if (item.chat_type && !map.has(item.chat_type)) {
        map.set(item.chat_type, normalizeWeight(item.weight));
      }
    }
    return map;
  });

  const entityLookups = $derived.by(() => {
    const byId = new Map<string, ChatEntity>();
    const byJid = new Map<string, ChatEntity>();
    for (const entity of entities) {
      if (entity.id) byId.set(entity.id, entity);
      if (entity.wa_jid) byJid.set(entity.wa_jid, entity);
    }
    return { byId, byJid };
  });

  function normalizeWeight(weight: unknown): number | null {
    return typeof weight === 'number' && Number.isFinite(weight) && weight > 0
      ? Math.min(10, Math.max(1, Math.round(weight)))
      : null;
  }

  function timestamp(value: Date | string | null) {
    if (!value) return 0;
    const date = value instanceof Date ? value : new Date(value);
    return Number.isNaN(date.getTime()) ? 0 : date.getTime();
  }

  function getPeriodStart(period: string) {
    const start = new Date();
    if (period === 'Hari ini') start.setHours(0, 0, 0, 0);
    else start.setDate(start.getDate() - (period === '7 hari' ? 7 : 30));
    return start.getTime();
  }

  function categoryOf(kind: string | null | undefined) {
    if (kind === ModelsEnums.KindGroup) return 'Grup';
    if (kind === ModelsEnums.KindCommunity) return 'Komunitas';
    return 'Personal';
  }

  function isGroupEntity(kind: string | null | undefined) {
    return kind === ModelsEnums.KindGroup || kind === ModelsEnums.KindCommunity;
  }

  function chatTypeLabel(chatType: string) {
    return CHAT_TYPE_LABELS[chatType] ?? chatType;
  }

  function priorityStyle(
    colorScore: number,
    urgency: string | null,
    isFromMe = false,
  ): BubbleStyle {
    if (urgency === ModelsEnums.Urgent) return URGENT_BUBBLE;
    if (colorScore > 0 && SCORE_STYLES[colorScore]) return SCORE_STYLES[colorScore];
    return isFromMe ? DEFAULT_OUTGOING_BUBBLE : DEFAULT_INCOMING_BUBBLE;
  }

  function priorityLabel(message: ChatMessage, msgWeight: number) {
    if (message.urgency === ModelsEnums.Urgent) return `URGENT · +${msgWeight}`;
    if (message.urgency === ModelsEnums.Penting) return `PENTING · +${msgWeight}`;
    return `+${msgWeight}`;
  }

  function avatarBg(name: string | null) {
    const text = name ?? '';
    let hash = 0;
    for (let i = 0; i < text.length; i += 1) {
      hash = (hash * 31 + text.charCodeAt(i)) | 0;
    }
    return AVATAR_PALETTE[Math.abs(hash) % AVATAR_PALETTE.length];
  }

  function initials(name: string | null) {
    return (
      Array.from(name?.trim() ?? '')
        .slice(0, 2)
        .join('')
        .toLocaleUpperCase('id-ID') || '??'
    );
  }

  function senderLabel(message: ChatMessage) {
    return message.sender_name?.trim() || (message.is_from_me ? 'Saya' : 'Pengirim');
  }

  function mediaBadgeLabel(media: ChatMedia) {
    if (!media) return 'Media';
    const ext = media.extension ? ` ${media.extension.replace(/^\./, '').toUpperCase()}` : '';
    switch (media.category) {
      case 'IMAGES':
        return 'Foto';
      case 'VIDEO':
        return 'Video';
      case 'AUDIO':
        return 'Audio';
      case 'DOCUMENTS':
        return `Dokumen${ext}`;
      default:
        return `Media${ext}`;
    }
  }

  function countMapToList(counts: Map<string, number>, formatLabel?: (raw: string) => string) {
    const maxCount = Math.max(0, ...counts.values());
    return Array.from(counts, ([raw, count]) => ({
      key: raw,
      label: formatLabel ? formatLabel(raw) : raw,
      count,
      percent: maxCount === 0 ? 0 : Math.round((count / maxCount) * 100),
    })).sort((a, b) => b.count - a.count || a.label.localeCompare(b.label, 'id-ID'));
  }

  function formatAmount(amount: number, isIncome: boolean) {
    const safeAmount = Number.isFinite(amount) ? Math.abs(amount) : 0;
    const value = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 }).format(safeAmount);
    return `${isIncome ? '+' : '−'} Rp${value}`;
  }

  function bubbleTimeLabel(value: Date | string | null) {
    const time = timestamp(value);
    if (!time) return '';
    const date = new Date(time);
    const now = new Date();
    const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const target = new Date(date.getFullYear(), date.getMonth(), date.getDate());
    const diffDays = Math.round((today.getTime() - target.getTime()) / 86400000);
    const clock = date
      .toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })
      .replace(':', '.');

    if (diffDays === 0) return clock;
    if (diffDays === 1) return `Kemarin · ${clock}`;
    const shortDate = date.toLocaleDateString('id-ID', { day: 'numeric', month: 'short' });
    return `${shortDate} · ${clock}`;
  }

  function toNumber(value: unknown) {
    const num = Number(value ?? 0);
    return Number.isFinite(num) ? num : 0;
  }

  // Satu pass agregasi untuk seluruh KPI, distribusi, chat aktif, dan pool top 20 chat
  const periodSummary = $derived.by(() => {
    const startTs = getPeriodStart(pageState.view.period);
    const { byId, byJid } = entityLookups;
    const buckets = new Map<string, ChatBucket>();
    const chatTypeMap = new Map<string, number>();
    const relationMap = new Map<string, number>();

    let messageTotal = 0;
    let urgentCount = 0;
    let importantCount = 0;
    let spamCount = 0;

    for (const message of messages) {
      const ts = timestamp(message.created_at);
      if (ts < startTs) continue;

      messageTotal += 1;

      const chatTypeKey = message.chat_type ?? 'UNKNOWN';
      chatTypeMap.set(chatTypeKey, (chatTypeMap.get(chatTypeKey) ?? 0) + 1);

      const entity =
        (message.chat_entities_id ? byId.get(message.chat_entities_id) : undefined) ??
        (message.chat_jid ? byJid.get(message.chat_jid) : undefined) ??
        null;

      const resolvedRelation = message.is_from_me
        ? (entity?.relation ?? message.relation ?? 'UNKNOWN')
        : (message.relation ?? entity?.relation ?? 'UNKNOWN');
      relationMap.set(resolvedRelation, (relationMap.get(resolvedRelation) ?? 0) + 1);

      const isUrgent = message.urgency === ModelsEnums.Urgent;
      if (isUrgent) urgentCount += 1;
      else if (message.urgency === ModelsEnums.Penting) importantCount += 1;
      if (message.chat_type === ModelsEnums.ChatSpam) spamCount += 1;

      const chatKey =
        entity?.id ??
        (message.chat_entities_id || message.chat_jid || message.sender_jid || message.id || '');
      if (!chatKey) continue;

      let bucket = buckets.get(chatKey);
      if (!bucket) {
        const displayName =
          entity?.display_name ??
          entity?.nomor ??
          entity?.wa_jid ??
          message.chat_name ??
          message.sender_name ??
          message.nomor ??
          message.chat_jid ??
          'Chat';

        bucket = {
          key: chatKey,
          roomParam:
            entity?.id ?? (message.chat_entities_id || entity?.wa_jid || message.chat_jid || ''),
          entity,
          name: displayName,
          relation: entity?.relation ?? message.relation ?? 'UNKNOWN',
          category: categoryOf(entity?.kind),
          isGroup: isGroupEntity(entity?.kind),
          messageCount: 0,
          unseenCount: 0,
          unseenWeight: 0,
          seenWeight: 0,
          unseenUrgentCount: 0,
          hasAnyUrgent: false,
          maxColorScore: 0,
          latestTs: 0,
          latestContent: null,
          latestUnseen: null,
          latestUnseenUrgent: null,
        };
        buckets.set(chatKey, bucket);
      }

      bucket.messageCount += 1;
      if (ts >= bucket.latestTs) bucket.latestTs = ts;

      const media = message.id ? (MediaChat.medias?.[message.id] ?? null) : null;
      const hasText = Boolean(message.text?.trim());
      const hasMedia = Boolean(message.has_media || media?.media_url || message.media?.length);
      if (!hasText && !hasMedia) continue;

      const seen = message.seen === true;
      const relationWeight = (resolvedRelation ? relationWeightMap.get(resolvedRelation) : null) ?? 0;
      const chatTypeWeight =
        (message.chat_type ? chatTypeWeightMap.get(message.chat_type) : null) ?? 0;
      const msgWeight = relationWeight + chatTypeWeight;
      const colorScore = msgWeight > 0 ? Math.min(10, Math.max(1, Math.round(msgWeight / 2))) : 0;

      const prepared: PreparedMessage = {
        message,
        media,
        hasText,
        hasMedia,
        ts,
        seen,
        msgWeight,
        colorScore,
      };

      if (isUrgent) bucket.hasAnyUrgent = true;
      if (colorScore > bucket.maxColorScore) bucket.maxColorScore = colorScore;

      if (seen) {
        bucket.seenWeight += msgWeight;
      } else {
        bucket.unseenCount += 1;
        bucket.unseenWeight += msgWeight;
        if (isUrgent) {
          bucket.unseenUrgentCount += 1;
          if (!bucket.latestUnseenUrgent || ts >= bucket.latestUnseenUrgent.ts) {
            bucket.latestUnseenUrgent = prepared;
          }
        }
        if (!bucket.latestUnseen || ts >= bucket.latestUnseen.ts) {
          bucket.latestUnseen = prepared;
        }
      }

      if (!bucket.latestContent || ts >= bucket.latestContent.ts) {
        bucket.latestContent = prepared;
      }
    }

    const allChats = Array.from(buckets.values()).map((bucket) => {
      const preview = bucket.latestUnseenUrgent ?? bucket.latestUnseen ?? bucket.latestContent;
      const hasUnseenUrgent = bucket.unseenUrgentCount > 0;
      const colorScore =
        bucket.maxColorScore ||
        ((bucket.relation ? relationWeightMap.get(bucket.relation) : null) ?? 0);

      return {
        ...bucket,
        preview,
        hasUnseenUrgent,
        colorScore,
        totalWeight: bucket.unseenWeight + bucket.seenWeight,
        accent: priorityStyle(colorScore, bucket.hasAnyUrgent ? ModelsEnums.Urgent : null),
        weightBadge: priorityStyle(colorScore, null),
        bubbleStyle: preview
          ? priorityStyle(preview.colorScore, preview.message.urgency, preview.message.is_from_me === true)
          : DEFAULT_INCOMING_BUBBLE,
        avatarColor: avatarBg(bucket.name),
        avatarInitials: initials(bucket.name),
      };
    });

    const eligibleForSummary = allChats.filter((chat) => chat.preview !== null);

    // Ambil maksimal 20 chat dengan bobot/prioritas tertinggi
    const top20Pool = [...eligibleForSummary]
      .sort((a, b) => {
        const urgentDiff = Number(b.hasUnseenUrgent) - Number(a.hasUnseenUrgent);
        if (urgentDiff !== 0) return urgentDiff;
        const unseenDiff = b.unseenWeight - a.unseenWeight;
        if (unseenDiff !== 0) return unseenDiff;
        const seenDiff = b.seenWeight - a.seenWeight;
        if (seenDiff !== 0) return seenDiff;
        return b.latestTs - a.latestTs;
      })
      .slice(0, MAX_SUMMARY_CHATS);

    const activeEntities = [...allChats]
      .sort((a, b) => b.messageCount - a.messageCount || b.latestTs - a.latestTs)
      .slice(0, 4);

    let transactionCount = 0;
    let incomeTotal = 0;
    let expenseTotal = 0;
    for (const tx of transactions) {
      if (timestamp(tx.transaction_date) < startTs) continue;
      transactionCount += 1;
      const amount = toNumber(tx.amount);
      if (tx.type === 'INCOME') incomeTotal += amount;
      else if (tx.type === 'EXPENSE') expenseTotal += amount;
    }

    return {
      messageTotal,
      urgentCount,
      importantCount,
      spamCount,
      transactionCount,
      incomeTotal,
      expenseTotal,
      eligibleChatCount: eligibleForSummary.length,
      top20Pool,
      activeEntities,
      chatTypeCounts: countMapToList(chatTypeMap, chatTypeLabel),
      relationCounts: countMapToList(relationMap),
    };
  });

  const topChats = $derived.by(() => {
    const list = [...periodSummary.top20Pool];
    if (pageState.view.sort === 'terbaru') {
      return list.sort((a, b) => b.latestTs - a.latestTs);
    }
    if (pageState.view.sort === 'urgent') {
      return list.sort(
        (a, b) =>
          Number(b.hasUnseenUrgent) - Number(a.hasUnseenUrgent) ||
          b.unseenWeight - a.unseenWeight ||
          b.seenWeight - a.seenWeight ||
          b.latestTs - a.latestTs,
      );
    }
    // 'skor': urutkan murni berdasarkan bobot unseen lalu seen
    return list.sort(
      (a, b) =>
        b.unseenWeight - a.unseenWeight ||
        b.seenWeight - a.seenWeight ||
        b.latestTs - a.latestTs,
    );
  });
</script>

<svelte:head>
  <title>{data.title}</title>
</svelte:head>

<div class="flex min-w-0 flex-1 flex-col gap-4 p-6">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <h1 class="m-0 text-[24px] font-bold">Ringkasan</h1>
    <span class="text-[13px] text-murot-primary">
      ● {UsersDataState.bs?.status ?? 'Status bot tidak tersedia'}
    </span>
  </div>

  <div class="flex flex-wrap gap-2">
    {#each pageState.blueprint.periods as period (period)}
      <button
        type="button"
        class="murot-btn {pageState.view.period === period
          ? 'murot-btn-primary'
          : 'murot-btn-secondary'}"
        onclick={() => pageState.setPeriod(period)}
      >
        {period}
      </button>
    {/each}
    
  </div>

  <section class="flex min-w-0 flex-col gap-2.5">
    <div class="flex flex-wrap items-center justify-between gap-2.5">
      <div>
        <h2 class="m-0 text-[16px] font-bold">Chat penting</h2>
        <span class="text-[12px] text-murot-muted">
          {#if periodSummary.eligibleChatCount > MAX_SUMMARY_CHATS}
            Menampilkan {topChats.length} dari {periodSummary.eligibleChatCount} chat berbobot tertinggi
          {:else}
            Menampilkan {topChats.length} chat berbobot tertinggi dalam periode
          {/if}
        </span>
      </div>
      <div class="flex gap-1.5">
        <button
          type="button"
          class="murot-btn {pageState.view.sort === 'skor'
            ? 'murot-btn-primary'
            : 'murot-btn-secondary'}"
          onclick={() => pageState.setSort('skor')}
        >
          Bobot
        </button>
        <button
          type="button"
          class="murot-btn {pageState.view.sort === 'terbaru'
            ? 'murot-btn-primary'
            : 'murot-btn-secondary'}"
          onclick={() => pageState.setSort('terbaru')}
        >
          Terbaru
        </button>
        <button
          type="button"
          class="murot-btn {pageState.view.sort === 'urgent'
            ? 'murot-btn-primary'
            : 'murot-btn-secondary'}"
          onclick={() => pageState.setSort('urgent')}
        >
          Urgent dulu
        </button>
      </div>
    </div>

    <div
      class="murot-strip flex snap-x snap-proximity gap-3 overflow-x-auto rounded-xl border border-[#d1d7db] p-3.5"
      style="background-color:#efeae2;background-image:radial-gradient(rgba(11,20,26,0.045) 1px, transparent 1px);background-size:20px 20px;"
    >
      {#each topChats as chat (chat.key)}
        {@const preview = chat.preview!}
        {@const href = chat.roomParam ? `/chat?room=${encodeURIComponent(chat.roomParam)}` : '/chat'}

        <a
          {href}
          class="group flex w-[285px] flex-none snap-start flex-col overflow-hidden rounded-xl border border-[#d1d7db] bg-white text-[#111b21] no-underline shadow-[0_1px_2px_rgba(11,20,26,0.08)] transition-all hover:border-[#008069]/50 hover:shadow-[0_3px_8px_rgba(11,20,26,0.12)]"
          style:box-shadow={chat.hasAnyUrgent || chat.colorScore >= 7
            ? `inset 3px 0 0 ${chat.accent.border}, 0 1px 2px rgba(11,20,26,0.08)`
            : undefined}
        >
          <div class="flex items-center gap-2.5 border-b border-[#e9edef] bg-[#f0f2f5] px-3 py-2">
            <span
              class="flex h-9 w-9 flex-none items-center justify-center rounded-full text-[12px] font-semibold text-white"
              style:background-color={chat.avatarColor}
            >
              {chat.avatarInitials}
            </span>

            <div class="min-w-0 flex-1">
              <div class="truncate text-[13.5px] font-semibold text-[#111b21] group-hover:text-[#008069]">
                {chat.name}
              </div>
              <div class="truncate text-[11px] text-[#667781]">
                {chat.relation} · {chat.category}
              </div>
            </div>

            {#if chat.unseenCount > 0}
              <span
                class="flex h-5 min-w-[20px] flex-none items-center justify-center rounded-full px-1.5 text-[11px] font-semibold text-white"
                style:background-color={chat.hasUnseenUrgent ? '#b91c1c' : '#008069'}
              >
                {chat.unseenCount}
              </span>
            {/if}
          </div>

          <div
            class="flex flex-1 flex-col justify-center px-3 py-2.5"
            style="background-color:#efeae2;background-image:radial-gradient(rgba(11,20,26,0.035) 1px, transparent 1px);background-size:18px 18px;"
          >
            <div
              class="flex w-full {preview.message.is_from_me ? 'justify-end' : 'justify-start'}"
            >
              <div
                class="max-w-[96%] whitespace-pre-wrap break-words rounded-lg border px-2.5 pb-1.5 pt-1.5 text-[13px] leading-[1.35] shadow-[0_1px_0.5px_rgba(11,20,26,0.13)] {preview
                  .message.is_from_me
                  ? 'rounded-tr-none'
                  : 'rounded-tl-none'}"
                style:background-color={chat.bubbleStyle.background}
                style:border-color={chat.bubbleStyle.border}
                style:color={chat.bubbleStyle.color}
              >
                {#if chat.isGroup && !preview.message.is_from_me}
                  {@const sender = senderLabel(preview.message)}
                  <div class="mb-0.5 truncate text-[11.5px] font-semibold" style:color={avatarBg(sender)}>
                    {sender}
                  </div>
                {/if}

                {#if preview.hasMedia}
                  {#if preview.media?.media_url && preview.media.category === 'IMAGES'}
                    <img
                      src={preview.media.media_url}
                      alt={preview.message.text ?? 'Gambar'}
                      loading="lazy"
                      class="mb-1.5 max-h-[110px] w-full rounded-md object-cover"
                    />
                  {:else}
                    <div
                      class="mb-1 inline-flex items-center gap-1 rounded bg-black/5 px-1.5 py-0.5 text-[11px] font-medium"
                      style:color={chat.bubbleStyle.metadataColor}
                    >
                      <span>{mediaBadgeLabel(preview.media)}</span>
                    </div>
                  {/if}
                {/if}

                {#if preview.hasText}
                  <div class="line-clamp-3">{preview.message.text?.trim()}</div>
                {/if}

                <div
                  class="mt-1.5 flex items-center justify-between gap-3 text-[10px] font-medium opacity-90"
                  style:color={chat.bubbleStyle.metadataColor}
                >
                  <span class="rounded bg-black/5 px-1.5 py-[1px] font-semibold">
                    {priorityLabel(preview.message, preview.msgWeight)}
                  </span>
                  <span class="inline-flex items-center gap-1 whitespace-nowrap">
                    <span>{bubbleTimeLabel(preview.message.created_at)}</span>
                    {#if preview.message.is_from_me}
                      <svg
                        class="h-3.5 w-3.5"
                        viewBox="0 0 18 18"
                        fill="none"
                        stroke={preview.seen ? '#53bdeb' : 'currentColor'}
                        stroke-width="1.8"
                        stroke-linecap="round"
                        stroke-linejoin="round"
                        aria-hidden="true"
                      >
                        <path d="M1.5 9.5 5 13l7-7"></path>
                        <path d="M6.5 9.5 10 13l7-7"></path>
                      </svg>
                    {/if}
                  </span>
                </div>
              </div>
            </div>
          </div>

          <div
            class="flex items-center justify-between gap-2 border-t border-[#e9edef] bg-white px-3 py-1.5 text-[11px]"
          >
            <div class="flex min-w-0 flex-wrap items-center gap-1">
              {#if chat.hasUnseenUrgent}
                <span
                  class="rounded border border-[#b91c1c] bg-[#fee2e2] px-1.5 py-0.5 font-semibold text-[#7f1d1d]"
                >
                  URGENT ({chat.unseenUrgentCount})
                </span>
              {:else if chat.hasAnyUrgent}
                <span
                  class="rounded border border-[#b91c1c] bg-[#fee2e2] px-1.5 py-0.5 font-semibold text-[#7f1d1d] opacity-75"
                >
                  URGENT · seen
                </span>
              {/if}

              {#if chat.unseenWeight > 0}
                <span
                  class="rounded px-1.5 py-0.5 font-semibold"
                  style:background-color={chat.weightBadge.background}
                  style:color={chat.weightBadge.metadataColor}
                  style:border={`1px solid ${chat.weightBadge.border}`}
                >
                  Baru {chat.unseenWeight}
                </span>
              {/if}

              {#if chat.seenWeight > 0}
                <span
                  class="rounded border border-[#d1d7db] bg-[#f0f2f5] px-1.5 py-0.5 font-medium text-[#667781]"
                >
                  Seen {chat.seenWeight}
                </span>
              {/if}
            </div>

            <span class="flex-none text-[#667781]">{chat.messageCount} pesan</span>
          </div>
        </a>
      {:else}
        <div class="flex w-full justify-center py-6">
          <span class="rounded-lg bg-white/90 px-4 py-2 text-[13px] text-[#54656f] shadow-sm">
            Belum ada pesan tersimpan pada periode ini.
          </span>
        </div>
      {/each}
    </div>
  </section>

  <div class="grid grid-cols-1 items-stretch gap-3.5 lg:grid-cols-[1.5fr_1fr_1fr]">
    <section
      class="flex min-w-0 flex-col gap-2.5 rounded-[10px] border border-murot-border bg-white p-3.5"
    >
      <h2 class="m-0 text-[14px] font-bold">Rangkuman AI</h2>
      <p class="m-0 text-[13px] leading-[1.6] text-murot-muted">
        Belum ada rangkuman AI tersimpan dari backend.
      </p>
    </section>

    <section
      class="flex min-w-0 flex-col gap-2.5 rounded-[10px] border border-murot-border bg-white p-3.5"
    >
      <h2 class="m-0 text-[14px] font-bold">Chat paling aktif</h2>
      {#each periodSummary.activeEntities as entity (entity.key)}
        <div
          class="flex justify-between gap-2 border-t border-murot-surface-muted pt-2 text-[13px]"
        >
          <span class="truncate text-murot-muted">{entity.name}</span>
          <b class="flex-none">{entity.messageCount} pesan</b>
        </div>
      {:else}
        <span class="text-[13px] text-murot-muted">Belum ada data relasi.</span>
      {/each}
    </section>

    <section
      class="flex min-w-0 flex-col gap-2.5 rounded-[10px] border border-murot-border bg-white p-3.5"
    >
      <h2 class="m-0 text-[14px] font-bold">Aktivitas asisten</h2>
      <div class="flex justify-between gap-2 text-[13px]">
        <span class="text-murot-muted">Balasan otomatis</span>
        <b>{UsersDataState.us?.auto_reply_enabled ? 'Aktif' : 'Nonaktif'}</b>
      </div>
      <div class="flex justify-between gap-2 text-[13px]">
        <span class="text-murot-muted">Balas saat online</span>
        <b>{UsersDataState.us?.reply_when_online ? 'Aktif' : 'Nonaktif'}</b>
      </div>
      <div class="flex justify-between gap-2 text-[13px]">
        <span class="text-murot-muted">Pesan terjadwal</span>
        <b>{scheduledChats.length}</b>
      </div>
    </section>
  </div>

  <div class="grid grid-cols-2 items-stretch gap-3.5 sm:grid-cols-3 lg:grid-cols-5">
    {#each [
      { label: 'Pesan', value: periodSummary.messageTotal, color: '#141a17' },
      { label: 'Urgent', value: periodSummary.urgentCount, color: '#a3261b' },
      { label: 'Penting', value: periodSummary.importantCount, color: '#8a5200' },
      { label: 'Spam', value: periodSummary.spamCount, color: '#a3261b' },
      { label: 'Transaksi', value: periodSummary.transactionCount, color: '#141a17' },
    ] as kpi (kpi.label)}
      <div
        class="flex min-w-0 flex-col gap-1.5 rounded-[10px] border border-murot-border bg-white p-3.5"
      >
        <span class="text-[13px] text-murot-muted">{kpi.label}</span>
        <b class="text-[24px] font-bold" style:color={kpi.color}>{kpi.value}</b>
      </div>
    {/each}
  </div>

  <div class="grid grid-cols-1 items-stretch gap-3.5 lg:grid-cols-3">
    <section
      class="flex min-w-0 flex-col gap-3 rounded-[10px] border border-murot-border bg-white p-3.5"
    >
      <h2 class="m-0 text-[14px] font-bold">Jenis chat</h2>
      {#each periodSummary.chatTypeCounts as item (item.key)}
        <div class="flex flex-col gap-1">
          <div class="flex justify-between gap-2 text-[12px]">
            <span class="truncate">{item.label}</span>
            <b>{item.count}</b>
          </div>
          <div class="h-2 rounded bg-murot-surface-muted">
            <div class="h-2 rounded bg-murot-primary" style:width={`${item.percent}%`}></div>
          </div>
        </div>
      {:else}
        <span class="text-[13px] text-murot-muted">Belum ada klasifikasi chat.</span>
      {/each}
    </section>

    <section
      class="flex min-w-0 flex-col gap-3 rounded-[10px] border border-murot-border bg-white p-3.5"
    >
      <h2 class="m-0 text-[14px] font-bold">Pesan per relasi</h2>
      {#each periodSummary.relationCounts as item (item.key)}
        <div class="flex flex-col gap-1">
          <div class="flex justify-between gap-2 text-[12px]">
            <span class="truncate">{item.label}</span>
            <b>{item.count}</b>
          </div>
          <div class="h-2 rounded bg-murot-surface-muted">
            <div class="h-2 rounded bg-murot-primary" style:width={`${item.percent}%`}></div>
          </div>
        </div>
      {:else}
        <span class="text-[13px] text-murot-muted">Belum ada klasifikasi relasi.</span>
      {/each}
    </section>

    <section
      class="flex min-w-0 flex-col gap-3 rounded-[10px] border border-murot-border bg-white p-3.5"
    >
      <h2 class="m-0 text-[14px] font-bold">Arus transaksi</h2>
      <div class="flex justify-between text-[13px]">
        <span class="text-murot-muted">Pemasukan</span>
        <b class="text-murot-blue">{formatAmount(periodSummary.incomeTotal, true)}</b>
      </div>
      <div class="flex justify-between text-[13px]">
        <span class="text-murot-muted">Pengeluaran</span>
        <b class="text-murot-warn">{formatAmount(periodSummary.expenseTotal, false)}</b>
      </div>
      <div class="flex justify-between border-t border-murot-surface-muted pt-2 text-[13px]">
        <span class="text-murot-muted">Jumlah catatan</span>
        <b>{periodSummary.transactionCount}</b>
      </div>
      <a href="/keuangan" class="murot-btn murot-btn-secondary self-start">Buka Keuangan</a>
    </section>
  </div>
</div>