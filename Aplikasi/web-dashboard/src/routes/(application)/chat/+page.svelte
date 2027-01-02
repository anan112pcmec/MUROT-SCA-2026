<script lang="ts">
  import type { PageProps } from './$types';
  import { page } from '$app/state';
  import { ChatPageState } from './state.svelte';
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
  };

  type EnrichedMessage = PreparedMessage & {
    isFromMe: boolean;
    msgWeight: number;
    colorScore: number;
    bubbleStyle: BubbleStyle;
  };

  const AVATAR_PALETTE = ['#008069', '#1f7aec', '#8b5cf6', '#d97706', '#db2777', '#0f766e'];

  const DEFAULT_BUBBLE_STYLE: BubbleStyle = {
    background: '#ffffff',
    border: '#dde3df',
    color: '#111b21',
    metadataColor: '#667781',
  };

  const URGENT_BUBBLE_STYLE: BubbleStyle = {
    background: '#fee2e2',
    border: '#b91c1c',
    color: '#2f3732',
    metadataColor: '#7f1d1d',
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
  const pageState = new ChatPageState();
  let statusMessage = $state('');
  let editingScheduledId = $state<string | null>(null);
  let chatContainerEl = $state<HTMLDivElement | null>(null);

  // Mencegah spam request update seen untuk pesan yang sama
  const markedSeenIds = new Set<string>();
  let seenObserver: IntersectionObserver | null = null;

  // Read-only consumption dari global state
  const entities = $derived(Object.values(UsersDataState.ce ?? {}).filter(Boolean));
  const scheduledChats = $derived(Object.values(UsersDataState.sc ?? {}).filter(Boolean));
  const messages = $derived(Object.values(MessagesChat.messages ?? {}).filter(Boolean));

  const scoreLegendMap = $derived(
    new Map<number, BubbleStyle>(
      pageState.blueprint.scoreLegend.map((item) => [
        item.score,
        {
          background: item.bg,
          border: item.border,
          color: item.color,
          metadataColor: item.color === '#fff' ? '#f0fdf4' : '#14532d',
        },
      ]),
    ),
  );

  const relationWeightMap = $derived.by(() => {
    const map = new Map<string, number | null>();
    for (const item of Object.values(UsersDataState.uprt ?? {})) {
      const key = cleanValue(item?.relation_type);
      if (key && !map.has(key)) {
        map.set(key, normalizeWeight(item.weight));
      }
    }
    return map;
  });

  const chatTypeWeightMap = $derived.by(() => {
    const map = new Map<string, number | null>();
    for (const item of Object.values(UsersDataState.upct ?? {})) {
      const key = cleanValue(item?.chat_type);
      if (key && !map.has(key)) {
        map.set(key, normalizeWeight(item.weight));
      }
    }
    return map;
  });

  // Hanya membersihkan spasi/nilai non-string; format JID & LID tidak diubah
  function cleanValue(value: unknown): string {
    if (typeof value === 'string') return value.trim();
    if (typeof value === 'number' && Number.isFinite(value)) return String(value);
    return '';
  }

  function pushToMap<T>(map: Map<string, T[]>, key: string, item: T) {
    const list = map.get(key);
    if (list) list.push(item);
    else map.set(key, [item]);
  }

  function dedupeMessages(lists: PreparedMessage[][]): PreparedMessage[] {
    const result: PreparedMessage[] = [];
    const seenRefs = new Set<PreparedMessage>();
    const seenIds = new Set<string>();

    for (const list of lists) {
      for (const item of list) {
        if (seenRefs.has(item)) continue;
        const msgId = cleanValue(item.message.id);
        if (msgId) {
          if (seenIds.has(msgId)) continue;
          seenIds.add(msgId);
        }
        seenRefs.add(item);
        result.push(item);
      }
    }

    return result;
  }

  function entityRoomKey(entity: ChatEntity, index: number): string {
    return (
      cleanValue(entity.id) ||
      cleanValue(entity.wa_jid) ||
      cleanValue(entity.wa_lid) ||
      `entity-${index}`
    );
  }

  function entityDisplayName(entity: ChatEntity, fallback = 'Tanpa nama'): string {
    return (
      cleanValue(entity.display_name) ||
      cleanValue(entity.nomor) ||
      cleanValue(entity.wa_jid) ||
      cleanValue(entity.wa_lid) ||
      fallback
    );
  }

  function normalizeWeight(weight: unknown): number | null {
    return typeof weight === 'number' && Number.isFinite(weight) && weight > 0
      ? Math.min(10, Math.max(1, Math.round(weight)))
      : null;
  }

  function categoryOf(kind: string | null) {
    if (kind === ModelsEnums.KindGroup) return 'Grup';
    if (kind === ModelsEnums.KindCommunity) return 'Komunitas';
    return 'Personal';
  }

  function isGroupEntity(entity: ChatEntity) {
    return entity.kind === ModelsEnums.KindGroup || entity.kind === ModelsEnums.KindCommunity;
  }

  function isSeen(message: ChatMessage) {
    return message.seen === true;
  }

  function resolveIsFromMe(message: ChatMessage, entity: ChatEntity): boolean {
    if (typeof message.is_from_me === 'boolean') return message.is_from_me;

    const entityId = cleanValue(message.chat_entities_id);
    const chatJid = cleanValue(message.chat_jid);
    const senderJid = cleanValue(message.sender_jid);

    // Fallback pola chat personal jika chat_entities_id kosong & chat_jid bisa berisi JID/LID
    if (!isGroupEntity(entity) && !entityId && chatJid && senderJid) {
      const entityJid = cleanValue(entity.wa_jid);
      const entityLid = cleanValue(entity.wa_lid);
      if (
        senderJid === chatJid ||
        (entityJid && senderJid === entityJid) ||
        (entityLid && senderJid === entityLid)
      ) {
        return false;
      }
      return true;
    }

    return false;
  }

  function timestamp(value: Date | string | null) {
    if (!value) return 0;
    const date = value instanceof Date ? value : new Date(value);
    return Number.isNaN(date.getTime()) ? 0 : date.getTime();
  }

  function priorityStyle(priority: number, urgency: string | null): BubbleStyle {
    if (urgency === ModelsEnums.Urgent) return URGENT_BUBBLE_STYLE;
    return scoreLegendMap.get(priority) ?? DEFAULT_BUBBLE_STYLE;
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

  function senderLabel(message: ChatMessage, isFromMe: boolean) {
    return cleanValue(message.sender_name) || (isFromMe ? 'Saya' : 'Pengirim');
  }

  function chatTypeLabel(chatType: string | null) {
    const key = cleanValue(chatType);
    return (key && CHAT_TYPE_LABELS[key]) || 'Jenis tidak diketahui';
  }

  function dayKey(value: Date | string | null) {
    if (!value) return '';
    const date = value instanceof Date ? value : new Date(value);
    if (Number.isNaN(date.getTime())) return '';
    return `${date.getFullYear()}-${date.getMonth() + 1}-${date.getDate()}`;
  }

  function dayLabel(value: Date | string | null) {
    if (!value) return '';
    const date = value instanceof Date ? value : new Date(value);
    if (Number.isNaN(date.getTime())) return '';

    const now = new Date();
    const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const target = new Date(date.getFullYear(), date.getMonth(), date.getDate());
    const diffDays = Math.round((today.getTime() - target.getTime()) / 86400000);

    if (diffDays === 0) return 'Hari ini';
    if (diffDays === 1) return 'Kemarin';
    return date.toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' });
  }

  function dateLabel(value: Date | string | null) {
    if (!value) return 'Waktu tidak tersedia';
    const date = value instanceof Date ? value : new Date(value);
    return Number.isNaN(date.getTime()) ? 'Waktu tidak tersedia' : date.toLocaleString('id-ID');
  }

  function clockLabel(value: Date | string | null) {
    if (!value) return '';
    const date = value instanceof Date ? value : new Date(value);
    return Number.isNaN(date.getTime())
      ? ''
      : date.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }).replace(':', '.');
  }

  function datetimeLocal(value: Date | string | null) {
    if (!value) return '';
    const date = value instanceof Date ? value : new Date(value);
    return Number.isNaN(date.getTime())
      ? ''
      : new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
  }

  function matchesRoomTarget(
    summary: { roomKey: string; entity: ChatEntity },
    rawTarget: string | null | undefined,
  ): boolean {
    const target = cleanValue(rawTarget);
    if (!target) return false;
    return (
      summary.roomKey === target ||
      cleanValue(summary.entity.id) === target ||
      cleanValue(summary.entity.wa_jid) === target ||
      cleanValue(summary.entity.wa_lid) === target
    );
  }

  // Indexing pesan per entity dalam satu pass (tanpa mutasi global state)
  const entitySummaries = $derived.by(() => {
    const validEntityIds = new Set<string>();
    for (const entity of entities) {
      const id = cleanValue(entity.id);
      if (id) validEntityIds.add(id);
    }

    const byEntityId = new Map<string, PreparedMessage[]>();
    // Di backend, chat_jid dapat berisi wa_jid maupun wa_lid (umumnya pada chat personal)
    const byChatJid = new Map<string, PreparedMessage[]>();

    for (const message of messages) {
      const msgId = cleanValue(message.id);
      const media = msgId ? (MediaChat.medias?.[msgId] ?? null) : null;
      const hasText = Boolean(cleanValue(message.text));
      const hasMedia = Boolean(message.has_media || media?.media_url || message.media?.length);
      if (!hasText && !hasMedia) continue;

      const prepared: PreparedMessage = {
        message,
        media,
        hasText,
        hasMedia,
        ts: timestamp(message.created_at),
        seen: isSeen(message),
      };

      const entityId = cleanValue(message.chat_entities_id);
      const chatJid = cleanValue(message.chat_jid);

      // Utamakan chat_entities_id jika valid di UsersDataState.ce;
      // jika kosong atau dangling, fallback ke chat_jid (yang bisa berisi JID maupun LID)
      if (entityId && validEntityIds.has(entityId)) {
        pushToMap(byEntityId, entityId, prepared);
      } else if (chatJid) {
        pushToMap(byChatJid, chatJid, prepared);
      }
    }

    return entities.map((entity, index) => {
      const entityId = cleanValue(entity.id);
      const entityJid = cleanValue(entity.wa_jid);
      const entityLid = cleanValue(entity.wa_lid);
      const entityRelation = cleanValue(entity.relation);

      const lists: PreparedMessage[][] = [];
      if (entityId) {
        const listById = byEntityId.get(entityId);
        if (listById) lists.push(listById);
      }
      if (entityJid) {
        const listByJid = byChatJid.get(entityJid);
        if (listByJid) lists.push(listByJid);
      }
      if (entityLid && entityLid !== entityJid) {
        const listByLid = byChatJid.get(entityLid);
        if (listByLid) lists.push(listByLid);
      }

      const rawList = dedupeMessages(lists);

      const entityMessages: EnrichedMessage[] = rawList
        .sort((a, b) => a.ts - b.ts)
        .map((item) => {
          const isFromMe = resolveIsFromMe(item.message, entity);
          const msgRelation = cleanValue(item.message.relation);
          const relation = isFromMe ? entityRelation : msgRelation || entityRelation;
          const chatType = cleanValue(item.message.chat_type);
          const relationWeight = (relation ? relationWeightMap.get(relation) : null) ?? 0;
          const chatTypeWeight = (chatType ? chatTypeWeightMap.get(chatType) : null) ?? 0;
          const msgWeight = relationWeight + chatTypeWeight;
          const colorScore =
            msgWeight > 0 ? Math.min(10, Math.max(1, Math.round(msgWeight / 2))) : 0;

          return {
            ...item,
            isFromMe,
            msgWeight,
            colorScore,
            bubbleStyle: priorityStyle(colorScore, item.message.urgency),
          };
        });

      const latest = entityMessages.at(-1) ?? null;
      const fallbackRelationWeight =
        (entityRelation ? relationWeightMap.get(entityRelation) : null) ?? 0;

      let unseenCount = 0;
      let unseenWeight = 0;
      let seenWeight = 0;
      let unseenUrgentCount = 0;
      let hasAnyUrgent = false;
      let maxColorScore = 0;

      for (const item of entityMessages) {
        const isUrgent = item.message.urgency === ModelsEnums.Urgent;
        if (isUrgent) hasAnyUrgent = true;
        if (item.colorScore > maxColorScore) maxColorScore = item.colorScore;

        if (item.seen) {
          seenWeight += item.msgWeight;
        } else {
          unseenCount += 1;
          unseenWeight += item.msgWeight;
          if (isUrgent) unseenUrgentCount += 1;
        }
      }

      const colorScore = entityMessages.length === 0 ? fallbackRelationWeight : maxColorScore;
      const finalSeenWeight = entityMessages.length === 0 ? fallbackRelationWeight : seenWeight;
      const roomKey = entityRoomKey(entity, index);
      const name = entityDisplayName(entity);
      const searchText = [
        entity.display_name,
        entity.nomor,
        entity.wa_jid,
        entity.wa_lid,
        latest?.message.text,
        entityRelation,
      ]
        .map(cleanValue)
        .filter(Boolean)
        .join(' ')
        .toLowerCase();

      return {
        roomKey,
        entity,
        name,
        relation: entityRelation,
        searchText,
        category: categoryOf(entity.kind),
        isGroup: isGroupEntity(entity),
        messages: entityMessages,
        latest,
        latestTs: latest?.ts ?? 0,
        preview: !latest ? 'Belum ada pesan tersimpan' : latest.message.text?.trim() || 'Media',
        unseenCount,
        unseenWeight,
        seenWeight: finalSeenWeight,
        unseenUrgentCount,
        hasUnseenUrgent: unseenUrgentCount > 0,
        hasAnyUrgent,
        colorScore,
        accent: priorityStyle(colorScore, hasAnyUrgent ? ModelsEnums.Urgent : null),
        weightBadge: priorityStyle(colorScore, null),
        avatarColor: avatarBg(name),
        avatarInitials: initials(name),
      };
    });
  });

  const visibleSummaries = $derived.by(() => {
    const query = pageState.view.searchQuery.trim().toLowerCase();
    return entitySummaries
      .filter(
        (summary) =>
          pageState.view.activeTab === 'Semua' || summary.category === pageState.view.activeTab,
      )
      .filter((summary) => {
        const textMatches = !query || summary.searchText.includes(query);
        const relationMatches =
          pageState.view.relationFilter === 'SEMUA' ||
          summary.relation === pageState.view.relationFilter;
        const typeMatches =
          pageState.view.chatTypeFilter === 'SEMUA' ||
          cleanValue(summary.latest?.message.chat_type) === pageState.view.chatTypeFilter;
        const urgencyMatches =
          pageState.view.urgencyFilter !== ModelsEnums.Urgent || summary.hasAnyUrgent;
        return textMatches && relationMatches && typeMatches && urgencyMatches;
      })
      .sort((a, b) => {
        // 1. Urgent yang belum dilihat selalu di paling atas
        const urgentDiff = Number(b.hasUnseenUrgent) - Number(a.hasUnseenUrgent);
        if (urgentDiff !== 0) return urgentDiff;

        // 2. Total bobot pesan yang BELUM dilihat (lebih kuat)
        const unseenDiff = b.unseenWeight - a.unseenWeight;
        if (unseenDiff !== 0) return unseenDiff;

        // 3. Total bobot pesan yang SUDAH dilihat (lebih lemah)
        const seenDiff = b.seenWeight - a.seenWeight;
        if (seenDiff !== 0) return seenDiff;

        // 4. Waktu pesan terbaru
        return b.latestTs - a.latestTs;
      });
  });

  const selectedSummary = $derived(
    visibleSummaries.find((summary) => matchesRoomTarget(summary, pageState.view.selectedRoomId)) ??
      visibleSummaries[0] ??
      null,
  );

  const selectedMessages = $derived.by(() => {
    if (!selectedSummary) return [];
    let lastDay = '';
    return selectedSummary.messages.map((item, index) => {
      const currentDay = dayKey(item.message.created_at);
      const showDayDivider = Boolean(currentDay) && currentDay !== lastDay;
      if (currentDay) lastDay = currentDay;
      return {
        ...item,
        key: cleanValue(item.message.id) || `${item.ts}-${index}`,
        showDayDivider,
        dayText: showDayDivider ? dayLabel(item.message.created_at) : '',
      };
    });
  });

  // Satu-satunya operasi tulis ke DB untuk pesan: update status seen lewat MessagesChat.Update
  // Tanpa mutasi langsung ke MessagesChat.messages dari halaman ini
  async function markSeen(messageId: string) {
    if (!messageId || markedSeenIds.has(messageId)) return;
    const message = MessagesChat.messages?.[messageId];
    if (!message || isSeen(message)) return;

    markedSeenIds.add(messageId);

    try {
      const status: unknown = await MessagesChat.Update({ ...message, id: messageId, seen: true });
      if (typeof status === 'number' && (status < 200 || status >= 300)) {
        markedSeenIds.delete(messageId);
      }
    } catch {
      markedSeenIds.delete(messageId);
    }
  }

  function observeVisibleMessage(node: HTMLElement, params: { id: string | null; seen: boolean }) {
    let currentId = params.id;
    let currentSeen = params.seen;

    const sync = () => {
      if (currentId && !currentSeen && !markedSeenIds.has(currentId)) {
        node.dataset.msgId = currentId;
        seenObserver?.observe(node);
      } else {
        seenObserver?.unobserve(node);
        delete node.dataset.msgId;
      }
    };

    sync();

    return {
      update(next: { id: string | null; seen: boolean }) {
        seenObserver?.unobserve(node);
        currentId = next.id;
        currentSeen = next.seen;
        sync();
      },
      destroy() {
        seenObserver?.unobserve(node);
        delete node.dataset.msgId;
      },
    };
  }

  // Pasang IntersectionObserver khusus di dalam canvas chat yang aktif
  $effect(() => {
    const root = chatContainerEl;
    if (!root) return;

    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (!entry.isIntersecting) continue;
          const el = entry.target as HTMLElement;
          const msgId = el.dataset.msgId;
          if (!msgId) continue;
          observer.unobserve(el);
          void markSeen(msgId);
        }
      },
      {
        root,
        threshold: 0.6,
      },
    );

    seenObserver = observer;

    // Setiap node [data-msg-id] sudah dijamin belum seen & belum ditandai oleh observeVisibleMessage
    for (const node of root.querySelectorAll<HTMLElement>('[data-msg-id]')) {
      const msgId = node.dataset.msgId;
      if (msgId && !markedSeenIds.has(msgId)) {
        observer.observe(node);
      }
    }

    return () => {
      observer.disconnect();
      if (seenObserver === observer) {
        seenObserver = null;
      }
    };
  });

  // Prioritas pencocokan query room: id -> wa_jid -> wa_lid
  $effect(() => {
    const roomParam = cleanValue(page.url.searchParams.get('room'));
    if (!roomParam) return;
    const room =
      entities.find((entity) => cleanValue(entity.id) === roomParam) ??
      entities.find((entity) => cleanValue(entity.wa_jid) === roomParam) ??
      entities.find((entity) => cleanValue(entity.wa_lid) === roomParam);
    const roomId = room
      ? cleanValue(room.id) || cleanValue(room.wa_jid) || cleanValue(room.wa_lid)
      : '';
    if (roomId) pageState.applyRoomFromQuery(roomId);
  });

  async function submitScheduled() {
    const form = pageState.view.scheduledForm;
    const targetName = form.target.trim().toLowerCase();
    const target =
      entities.find((entity) =>
        [entity.display_name, entity.nomor, entity.wa_jid, entity.wa_lid].some(
          (value) => cleanValue(value).toLowerCase() === targetName,
        ),
      ) ?? null;
    const targetJid = target ? cleanValue(target.wa_jid) || cleanValue(target.wa_lid) : '';
    const scheduledAt = new Date(form.scheduleLabel);
    if (!target || !targetJid || !cleanValue(target.kind) || !cleanValue(target.id)) {
      statusMessage = 'Pilih tujuan yang sudah terdaftar di Relasi.';
      return;
    }
    if (!form.message.trim() || !form.scheduleLabel || Number.isNaN(scheduledAt.getTime())) {
      statusMessage = 'Isi waktu jadwal dan pesan yang valid.';
      return;
    }
    const payload = {
      user_id: UsersDataState.u?.id,
      target_jid: targetJid,
      target_kind: target.kind,
      message_text: form.message.trim(),
      scheduled_at: scheduledAt.toISOString(),
      hari: null,
    };
    const status = editingScheduledId
      ? await UsersDataState.UpdateScheduledChat({ ...payload, id: editingScheduledId })
      : await UsersDataState.CreateScheduledChat(payload);
    if (status === 200 || status === 201) {
      form.target = '';
      form.scheduleLabel = '';
      form.message = '';
      editingScheduledId = null;
      statusMessage = 'Pesan terjadwal berhasil disimpan.';
    } else {
      statusMessage = `Gagal menyimpan pesan terjadwal (${status}).`;
    }
  }

  function editScheduled(item: (typeof scheduledChats)[number]) {
    editingScheduledId = item.id;
    pageState.view.scheduledForm.target =
      cleanValue(item.display_name) || cleanValue(item.nomor) || cleanValue(item.target_jid);
    pageState.view.scheduledForm.scheduleLabel = datetimeLocal(item.scheduled_at);
    pageState.view.scheduledForm.message = item.message_text ?? '';
  }

  async function deleteScheduled(id: string | null) {
    if (!id) return;
    const status = await UsersDataState.DeleteScheduledChat({ id });
    statusMessage =
      status === 200 ? 'Pesan terjadwal dihapus.' : `Gagal menghapus pesan terjadwal (${status}).`;
  }
</script>

<svelte:head>
  <title>{data.title}</title>
</svelte:head>

<div class="flex min-h-0 min-w-0 flex-1 overflow-hidden bg-[#f0f2f5]">
  <aside
    class="flex w-[360px] max-w-[42vw] flex-none flex-col overflow-hidden border-r border-[#d1d7db] bg-white"
  >
    <div class="flex h-[60px] flex-none items-center justify-between bg-[#f0f2f5] px-4">
      <h1 class="m-0 text-[20px] font-bold text-[#111b21]">Chat</h1>
      <button
        type="button"
        class="inline-flex cursor-pointer items-center gap-1.5 rounded-full border-0 px-3 py-1.5 text-[12px] font-semibold transition-colors {pageState
          .view.showScheduled
          ? 'bg-[#008069] text-white'
          : 'bg-white text-[#54656f] hover:bg-[#e9edef]'}"
        onclick={() => pageState.openScheduled()}
      >
        <span>Terjadwal</span>
        <span
          class="inline-flex min-w-[18px] items-center justify-center rounded-full px-1 text-[11px] {pageState
            .view.showScheduled
            ? 'bg-white/25 text-white'
            : 'bg-[#d9fdd3] text-[#17694a]'}"
        >
          {scheduledChats.length}
        </span>
      </button>
    </div>

    <div class="flex flex-none flex-col gap-2 border-b border-[#e9edef] bg-white px-3 py-2.5">
      <div class="relative flex items-center">
        <svg
          class="pointer-events-none absolute left-3 h-4 w-4 text-[#54656f]"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <circle cx="11" cy="11" r="8"></circle>
          <path d="m21 21-4.3-4.3"></path>
        </svg>
        <input
          aria-label="Cari chat"
          placeholder="Cari atau mulai pantau chat"
          class="h-[36px] w-full rounded-lg border-0 bg-[#f0f2f5] pl-9 pr-3 text-[13px] text-[#111b21] placeholder:text-[#667781] focus:outline-none focus:ring-1 focus:ring-[#008069]"
          bind:value={pageState.view.searchQuery}
        />
      </div>

      <div class="flex flex-wrap gap-1.5">
        {#each pageState.blueprint.tabs as tab (tab)}
          <button
            type="button"
            class="cursor-pointer rounded-full border-0 px-3 py-1 text-[12px] font-medium transition-colors {pageState
              .view.activeTab === tab
              ? 'bg-[#d9fdd3] text-[#008069]'
              : 'bg-[#f0f2f5] text-[#54656f] hover:bg-[#e9edef]'}"
            onclick={() => pageState.setTab(tab)}
          >
            {tab}
          </button>
        {/each}
      </div>

      <button
        type="button"
        class="cursor-pointer border-0 bg-transparent px-1 py-0 text-left font-sans text-[12px] font-medium text-[#54656f] hover:text-[#111b21]"
        onclick={() => pageState.toggleFilterBar()}
      >
        Filter relasi, jenis, urgensi {pageState.view.showFilterBar ? '▴' : '▾'}
      </button>

      {#if pageState.view.showFilterBar}
        <div class="grid grid-cols-2 gap-1.5 pt-0.5">
          <select
            aria-label="Filter relasi"
            class="h-[34px] rounded-lg border border-[#d1d7db] bg-white px-2 text-[12px] text-[#111b21]"
            bind:value={pageState.view.relationFilter}
          >
            <option value="SEMUA">Semua relasi</option>
            {#each ModelsEnums.RelationLabelValues as relation (relation)}
              <option value={relation}>{relation}</option>
            {/each}
          </select>
          <select
            aria-label="Filter jenis"
            class="h-[34px] rounded-lg border border-[#d1d7db] bg-white px-2 text-[12px] text-[#111b21]"
            bind:value={pageState.view.chatTypeFilter}
          >
            <option value="SEMUA">Semua jenis</option>
            {#each ModelsEnums.ChatTypeValues as chatType (chatType)}
              <option value={chatType}>{chatTypeLabel(chatType)}</option>
            {/each}
          </select>
          <select
            aria-label="Filter urgensi"
            class="col-span-2 h-[34px] rounded-lg border border-[#d1d7db] bg-white px-2 text-[12px] text-[#111b21]"
            bind:value={pageState.view.urgencyFilter}
          >
            <option value="SEMUA">Semua urgensi</option>
            <option value="URGENT">Urgent</option>
          </select>
        </div>
      {/if}
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto">
      {#each visibleSummaries as summary (summary.roomKey)}
        {@const isSelected =
          !pageState.view.showScheduled && selectedSummary?.roomKey === summary.roomKey}

        <button
          type="button"
          class="relative flex w-full cursor-pointer items-center gap-3 border-0 border-b border-[#f0f2f5] px-3 py-2.5 text-left transition-colors {isSelected
            ? 'bg-[#f0f2f5]'
            : 'bg-white hover:bg-[#f5f6f6]'}"
          style:box-shadow={isSelected || summary.hasAnyUrgent || summary.colorScore >= 7
            ? `inset 3px 0 0 ${summary.accent.border}`
            : 'none'}
          onclick={() => pageState.selectRoom(summary.roomKey)}
        >
          <span
            class="flex h-12 w-12 flex-none items-center justify-center rounded-full text-[15px] font-semibold text-white"
            style:background-color={summary.avatarColor}
          >
            {summary.avatarInitials}
          </span>

          <div class="flex min-w-0 flex-1 flex-col gap-0.5">
            <div class="flex items-center justify-between gap-2">
              <b class="truncate text-[15px] font-medium text-[#111b21]">{summary.name}</b>
              <span
                class="flex-none text-[11px] {summary.hasUnseenUrgent
                  ? 'font-semibold text-[#b91c1c]'
                  : 'text-[#667781]'}"
              >
                {clockLabel(summary.latest?.message.created_at ?? null)}
              </span>
            </div>

            <div class="flex items-center justify-between gap-2">
              <span class="truncate text-[13px] text-[#667781]">
                {#if summary.latest?.isFromMe}
                  <span class="mr-0.5 text-[#53bdeb]">✓✓</span>
                {/if}
                {summary.preview}
              </span>
              {#if summary.unseenCount > 0}
                <span
                  class="flex h-5 min-w-[20px] flex-none items-center justify-center rounded-full px-1.5 text-[11px] font-semibold text-white"
                  style:background-color={summary.hasUnseenUrgent ? '#b91c1c' : '#008069'}
                >
                  {summary.unseenCount}
                </span>
              {/if}
            </div>

            <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px]">
              {#if summary.hasUnseenUrgent}
                <span
                  class="rounded border border-[#b91c1c] bg-[#fee2e2] px-1.5 py-0.5 font-semibold text-[#7f1d1d]"
                >
                  URGENT ({summary.unseenUrgentCount})
                </span>
              {:else if summary.hasAnyUrgent}
                <span
                  class="rounded border border-[#b91c1c] bg-[#fee2e2] px-1.5 py-0.5 font-semibold text-[#7f1d1d] opacity-75"
                >
                  URGENT · seen
                </span>
              {/if}

              {#if summary.unseenWeight > 0}
                <span
                  class="rounded px-1.5 py-0.5 font-semibold"
                  style:background-color={summary.weightBadge.background}
                  style:color={summary.weightBadge.metadataColor}
                  style:border={`1px solid ${summary.weightBadge.border}`}
                >
                  Baru {summary.unseenWeight}
                </span>
              {/if}

              {#if summary.seenWeight > 0}
                <span
                  class="rounded border border-[#d1d7db] bg-[#f0f2f5] px-1.5 py-0.5 font-medium text-[#667781]"
                >
                  Seen {summary.seenWeight}
                </span>
              {/if}

              <span class="truncate font-medium text-[#667781]">
                {summary.relation || 'UNKNOWN'} · {summary.category}
              </span>
            </div>
          </div>
        </button>
      {:else}
        <div class="px-4 py-8 text-center text-[13px] text-[#667781]">
          Belum ada chat yang sesuai dengan filter.
        </div>
      {/each}
    </div>
  </aside>

  {#if pageState.view.showScheduled}
    <section class="flex min-w-0 flex-1 flex-col gap-3.5 overflow-auto bg-[#efeae2] p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="m-0 text-[20px] font-bold text-[#111b21]">Pesan terjadwal</h2>
        {#if statusMessage}
          <p
            role="status"
            class="m-0 rounded-full bg-white px-3 py-1 text-[12px] text-[#54656f] shadow-sm"
          >
            {statusMessage}
          </p>
        {/if}
      </div>
      <div class="grid grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)] items-start gap-4">
        <div
          class="flex flex-col gap-2.5 rounded-xl border border-[#d1d7db] bg-white p-4 shadow-sm"
        >
          <b class="text-[14px] text-[#111b21]">Daftar terjadwal</b>
          {#each scheduledChats as item (item.id)}
            <div class="flex flex-col gap-1.5 border-t border-[#f0f2f5] pt-2.5">
              <b class="text-[14px] text-[#111b21]">
                {cleanValue(item.display_name) ||
                  cleanValue(item.target_jid) ||
                  'Tujuan tidak diketahui'}
              </b>
              <span class="text-[12px] text-[#667781]">{dateLabel(item.scheduled_at)}</span>
              <span class="text-[13px] text-[#111b21]">{item.message_text ?? ''}</span>
              <div class="flex gap-2 pt-1">
                <button
                  type="button"
                  class="murot-btn murot-btn-secondary"
                  onclick={() => editScheduled(item)}
                >
                  Ubah
                </button>
                <button
                  type="button"
                  class="murot-btn murot-btn-secondary"
                  onclick={() => deleteScheduled(item.id)}
                >
                  Hapus
                </button>
              </div>
            </div>
          {:else}
            <span class="text-[13px] text-[#667781]">Belum ada pesan terjadwal.</span>
          {/each}
        </div>
        <div
          class="flex flex-col gap-2.5 rounded-xl border border-[#d1d7db] bg-white p-4 shadow-sm"
        >
          <b class="text-[14px] text-[#111b21]">
            {editingScheduledId ? 'Ubah jadwal' : 'Jadwalkan pesan'}
          </b>
          <input
            list="chat-targets"
            aria-label="Tujuan"
            placeholder="Cari tujuan yang sudah terdaftar"
            class="murot-input"
            bind:value={pageState.view.scheduledForm.target}
          />
          <datalist id="chat-targets">
            {#each entities as entity, index (`${entityRoomKey(entity, index)}-${index}`)}
              <option value={entityDisplayName(entity, '')}></option>
            {/each}
          </datalist>
          <input
            type="datetime-local"
            aria-label="Tanggal dan jam"
            class="murot-input"
            bind:value={pageState.view.scheduledForm.scheduleLabel}
          />
          <textarea
            aria-label="Isi pesan"
            placeholder="Isi pesan"
            rows="4"
            class="murot-input resize-y"
            bind:value={pageState.view.scheduledForm.message}></textarea>
          <button type="button" class="murot-btn murot-btn-primary" onclick={submitScheduled}>
            {editingScheduledId ? 'Simpan perubahan' : 'Jadwalkan'}
          </button>
        </div>
      </div>
    </section>
  {:else if selectedSummary}
    {@const headerName = entityDisplayName(selectedSummary.entity, 'Chat')}

    <section class="flex min-h-0 min-w-0 flex-1 flex-col bg-[#efeae2]">
      <header
        class="flex h-[60px] flex-none items-center justify-between gap-3 border-b border-[#d1d7db] bg-[#f0f2f5] px-4"
      >
        <div class="flex min-w-0 items-center gap-3">
          <span
            class="flex h-10 w-10 flex-none items-center justify-center rounded-full text-[13px] font-semibold text-white"
            style:background-color={selectedSummary.avatarColor}
          >
            {selectedSummary.avatarInitials}
          </span>
          <div class="min-w-0">
            <div class="truncate text-[15px] font-semibold text-[#111b21]">{headerName}</div>
            <div class="truncate text-[12px] text-[#667781]">
              {selectedSummary.relation || 'UNKNOWN'} · {selectedSummary.category}
            </div>
          </div>
        </div>

        <div class="flex flex-none items-center gap-1.5">
          {#if selectedSummary.hasUnseenUrgent}
            <span
              class="rounded-full border border-[#b91c1c] bg-[#fee2e2] px-2.5 py-1 text-[11px] font-semibold text-[#7f1d1d]"
            >
              URGENT ({selectedSummary.unseenUrgentCount})
            </span>
          {:else if selectedSummary.hasAnyUrgent}
            <span
              class="rounded-full border border-[#b91c1c] bg-[#fee2e2] px-2.5 py-1 text-[11px] font-semibold text-[#7f1d1d] opacity-75"
            >
              URGENT · seen
            </span>
          {/if}

          {#if selectedSummary.unseenWeight > 0}
            <span
              class="rounded-full px-2.5 py-1 text-[11px] font-semibold"
              style:background-color={selectedSummary.weightBadge.background}
              style:color={selectedSummary.weightBadge.metadataColor}
              style:border={`1px solid ${selectedSummary.weightBadge.border}`}
            >
              Baru {selectedSummary.unseenWeight}
            </span>
          {/if}

          <span
            class="rounded-full border border-[#d1d7db] bg-white px-2.5 py-1 text-[11px] font-medium text-[#667781]"
          >
            Seen {selectedSummary.seenWeight}
          </span>
        </div>
      </header>

      <div
        bind:this={chatContainerEl}
        class="flex min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto px-[6%] py-4"
        style="background-color:#efeae2;background-image:radial-gradient(rgba(11,20,26,0.045) 1px, transparent 1px);background-size:20px 20px;"
      >
        {#each selectedMessages as item (item.key)}
          {#if item.showDayDivider && item.dayText}
            <div class="my-2 flex justify-center">
              <span
                class="rounded-lg bg-white/90 px-3 py-1 text-[11px] font-medium text-[#54656f] shadow-[0_1px_0.5px_rgba(11,20,26,0.13)]"
              >
                {item.dayText}
              </span>
            </div>
          {/if}

          <div
            use:observeVisibleMessage={{ id: item.message.id, seen: item.seen }}
            class="flex w-full items-end gap-2 {item.isFromMe ? 'justify-end' : 'justify-start'}"
          >
            {#if selectedSummary.isGroup && !item.isFromMe}
              {@const sender = senderLabel(item.message, item.isFromMe)}
              <span
                aria-label="Inisial {sender}"
                class="mb-0.5 flex h-7 w-7 flex-none items-center justify-center rounded-full text-[10px] font-bold text-white"
                style:background-color={avatarBg(sender)}
              >
                {initials(sender)}
              </span>
            {/if}

            <div
              class="max-w-[74%] whitespace-pre-wrap break-words rounded-lg border px-2.5 pb-1.5 pt-1.5 text-[14px] leading-[1.35] shadow-[0_1px_0.5px_rgba(11,20,26,0.13)] {item.isFromMe
                ? 'rounded-tr-none'
                : 'rounded-tl-none'}"
              style:background-color={item.bubbleStyle.background}
              style:border-color={item.bubbleStyle.border}
              style:color={item.bubbleStyle.color}
            >
              {#if selectedSummary.isGroup && !item.isFromMe}
                {@const sender = senderLabel(item.message, item.isFromMe)}
                <div class="mb-0.5 text-[12px] font-semibold" style:color={avatarBg(sender)}>
                  {sender}
                </div>
              {/if}

              {#if item.hasMedia}
                {#if item.media?.media_url}
                  {#if item.media.category === 'IMAGES'}
                    <a
                      href={item.media.media_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      class="mb-1.5 block overflow-hidden rounded-md"
                    >
                      <img
                        src={item.media.media_url}
                        alt={item.message.text ?? 'Gambar'}
                        loading="lazy"
                        class="max-h-[320px] w-full rounded-md object-cover"
                      />
                    </a>
                  {:else if item.media.category === 'VIDEO'}
                    <video
                      src={item.media.media_url}
                      controls
                      preload="metadata"
                      class="mb-1.5 max-h-[320px] w-full rounded-md bg-black"
                    >
                      <track kind="captions" />
                    </video>
                  {:else if item.media.category === 'AUDIO'}
                    <audio
                      src={item.media.media_url}
                      controls
                      preload="metadata"
                      class="mb-1.5 w-[260px] max-w-full"
                    ></audio>
                  {:else if item.media.category === 'DOCUMENTS'}
                    <a
                      href={item.media.media_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      class="mb-1.5 flex items-center gap-2 rounded-md border border-[#d1d7db] bg-white/80 px-3 py-2 text-[13px] font-medium text-[#111b21] no-underline hover:bg-white"
                    >
                      <span>Dokumen {item.media.extension ?? ''}</span>
                    </a>
                  {:else}
                    <a
                      href={item.media.media_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      class="mb-1.5 inline-block text-[13px] underline"
                    >
                      Buka media {item.media.extension ?? ''}
                    </a>
                  {/if}
                {:else}
                  <div
                    class="mb-1.5 rounded-md border border-dashed border-[#8696a0] bg-white/40 px-3 py-2 text-[12px] text-[#54656f]"
                  >
                    Media belum tersedia
                  </div>
                {/if}
              {/if}

              {#if item.hasText}
                <span>{item.message.text}</span>
              {/if}

              <div
                class="mt-1 flex items-center justify-between gap-4 text-[10.5px] font-medium opacity-90"
                style:color={item.bubbleStyle.metadataColor}
              >
                <span class="rounded bg-black/5 px-1.5 py-[1px] font-semibold">
                  {priorityLabel(item.message, item.msgWeight)}
                </span>
                <span class="inline-flex items-center gap-1 whitespace-nowrap">
                  <span>{clockLabel(item.message.created_at)}</span>
                  {#if item.isFromMe}
                    <svg
                      class="h-3.5 w-3.5"
                      viewBox="0 0 18 18"
                      fill="none"
                      stroke="currentColor"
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
        {:else}
          <div class="flex flex-1 items-center justify-center">
            <span class="rounded-lg bg-white/90 px-4 py-2 text-[13px] text-[#54656f] shadow-sm">
              Belum ada pesan tersimpan untuk chat ini.
            </span>
          </div>
        {/each}
      </div>

      <div class="flex h-[56px] flex-none items-center justify-center bg-[#f0f2f5] px-4">
        <div
          class="flex h-[38px] w-full max-w-[680px] items-center justify-center rounded-lg bg-white px-4 text-[12px] text-[#667781] shadow-[0_1px_0.5px_rgba(11,20,26,0.06)]"
        >
          Mode pantau Murot-SCA · Balasan dilakukan melalui WhatsApp.
        </div>
      </div>
    </section>
  {:else}
    <div
      class="flex flex-1 flex-col items-center justify-center gap-2 border-b-[6px] border-[#008069] bg-[#f0f2f5] p-6 text-center"
    >
      <b class="text-[18px] font-medium text-[#41525d]">Murot-SCA Web</b>
      <span class="max-w-[360px] text-[13px] text-[#667781]">
        Pilih chat di sebelah kiri untuk melihat pesan tersimpan beserta sorotan prioritasnya.
      </span>
    </div>
  {/if}
</div>
