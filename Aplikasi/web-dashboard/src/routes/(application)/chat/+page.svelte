<script lang="ts">
  import type { PageProps } from './$types';
  import { page } from '$app/state';
  import { ChatPageState } from './state.svelte';
  import { MediaChat, MessagesChat, UsersDataState } from '#lib/state/global.svelte.ts';
  import { ModelsEnums } from '#lib/models/enums.ts';

  let { data }: PageProps = $props();
  const pageState = new ChatPageState();
  let statusMessage = $state('');
  let messageLoadStatus = $state('');
  let editingScheduledId = $state<string | null>(null);
  let chatContainerEl = $state<HTMLDivElement | null>(null);

  // Mencegah spam request update seen untuk pesan yang sama
  const markedSeenIds = new Set<string>();
  let seenObserver: IntersectionObserver | null = null;

  const entities = $derived(Object.values(UsersDataState.ce ?? {}));
  const scheduledChats = $derived(Object.values(UsersDataState.sc ?? {}));
  const messages = $derived(Object.values(MessagesChat.messages ?? {}));

  function categoryOf(kind: string | null) {
    if (kind === ModelsEnums.KindGroup) return 'Grup';
    if (kind === ModelsEnums.KindCommunity) return 'Komunitas';
    return 'Personal';
  }

  function isSeen(message: (typeof messages)[number]) {
    return message.seen === true;
  }

  function hasMessageContent(message: (typeof messages)[number]) {
    const hasText = Boolean(message.text?.trim());
    const media = message.id ? (MediaChat.medias?.[message.id] ?? null) : null;
    const hasMedia = Boolean(message.has_media || media?.media_url || message.media?.length);
    return hasText || hasMedia;
  }

  function messagesFor(entity: (typeof entities)[number]) {
    return messages
      .filter(
        (message) =>
          ((entity.id !== null && message.chat_entities_id === entity.id) ||
            (entity.wa_jid !== null && message.chat_jid === entity.wa_jid)) &&
          hasMessageContent(message),
      )
      .sort((a, b) => timestamp(a.created_at) - timestamp(b.created_at));
  }

  // Jumlah notifikasi chat: hanya menghitung pesan yang BELUM seen
  function entityUnseenCount(entity: (typeof entities)[number]) {
    return messagesFor(entity).filter((message) => !isSeen(message)).length;
  }

  function timestamp(value: Date | string | null) {
    if (!value) return 0;
    const date = value instanceof Date ? value : new Date(value);
    return Number.isNaN(date.getTime()) ? 0 : date.getTime();
  }

  function latestMessage(entity: (typeof entities)[number]) {
    return messagesFor(entity).at(-1);
  }

  function relationPreferenceWeight(relation: string | null) {
    if (!relation) return null;
    const preference = Object.values(UsersDataState.uprt ?? {}).find(
      (item) => item.relation_type === relation,
    );
    return typeof preference?.weight === 'number' &&
      Number.isFinite(preference.weight) &&
      preference.weight > 0
      ? Math.min(10, Math.max(1, Math.round(preference.weight)))
      : null;
  }

  function chatTypePreferenceWeight(chatType: string | null) {
    if (!chatType) return null;
    const preference = Object.values(UsersDataState.upct ?? {}).find(
      (item) => item.chat_type === chatType,
    );
    return typeof preference?.weight === 'number' &&
      Number.isFinite(preference.weight) &&
      preference.weight > 0
      ? Math.min(10, Math.max(1, Math.round(preference.weight)))
      : null;
  }

  function messageWeights(message: (typeof messages)[number], entity: (typeof entities)[number]) {
    const relation = message.is_from_me ? entity.relation : (message.relation ?? entity.relation);
    const relationWeight = relationPreferenceWeight(relation) ?? 0;
    const chatTypeWeight = chatTypePreferenceWeight(message.chat_type) ?? 0;
    return { relationWeight, chatTypeWeight, totalWeight: relationWeight + chatTypeWeight };
  }

  // Khusus warna highlighter bubble (1–10), tidak berubah walau sudah seen
  function messageColorScore(
    message: (typeof messages)[number],
    entity: (typeof entities)[number],
  ) {
    const { totalWeight } = messageWeights(message, entity);
    return totalWeight > 0 ? Math.min(10, Math.max(1, Math.round(totalWeight / 2))) : 0;
  }

  // Bobot pesan yang BELUM dilihat (prioritas utama)
  function entityUnseenWeight(entity: (typeof entities)[number]) {
    return messagesFor(entity)
      .filter((message) => !isSeen(message))
      .reduce((sum, message) => sum + messageWeights(message, entity).totalWeight, 0);
  }

  // Bobot pesan yang SUDAH dilihat (lebih lemah, dipakai setelah unseen habis)
  function entitySeenWeight(entity: (typeof entities)[number]) {
    const list = messagesFor(entity);
    if (list.length === 0) {
      return relationPreferenceWeight(entity.relation) ?? 0;
    }
    return list
      .filter((message) => isSeen(message))
      .reduce((sum, message) => sum + messageWeights(message, entity).totalWeight, 0);
  }

  // Urgent yang masih BELUM dilihat (penentu priority naik ke atas)
  function entityUnseenUrgentCount(entity: (typeof entities)[number]) {
    return messagesFor(entity).filter(
      (message) => message.urgency === ModelsEnums.Urgent && !isSeen(message),
    ).length;
  }

  // Total urgent (termasuk yang sudah seen) — hanya untuk mempertahankan highlighter
  function entityHasAnyUrgent(entity: (typeof entities)[number]) {
    return messagesFor(entity).some((message) => message.urgency === ModelsEnums.Urgent);
  }

  function entityColorScore(entity: (typeof entities)[number]) {
    const list = messagesFor(entity);
    if (list.length === 0) {
      return relationPreferenceWeight(entity.relation) ?? 0;
    }
    return Math.max(...list.map((message) => messageColorScore(message, entity)));
  }

  function priorityLabel(message: (typeof messages)[number], msgWeight: number) {
    if (message.urgency === ModelsEnums.Urgent) return `URGENT · +${msgWeight}`;
    if (message.urgency === ModelsEnums.Penting) return `PENTING · +${msgWeight}`;
    return `+${msgWeight}`;
  }

  // Highlighter tetap sama untuk URGENT walau sudah seen
  function priorityStyle(priority: number, urgency: string | null) {
    if (urgency === ModelsEnums.Urgent) {
      return {
        background: '#fee2e2',
        border: '#b91c1c',
        color: '#2f3732',
        metadataColor: '#7f1d1d',
      };
    }

    const swatch = pageState.blueprint.scoreLegend.find((item) => item.score === priority);
    return swatch
      ? {
          background: swatch.bg,
          border: swatch.border,
          color: swatch.color,
          metadataColor: swatch.color === '#fff' ? '#f0fdf4' : '#14532d',
        }
      : {
          background: '#ffffff',
          border: '#dde3df',
          color: '#111b21',
          metadataColor: '#667781',
        };
  }

  function avatarBg(name: string | null) {
    const palette = ['#008069', '#1f7aec', '#8b5cf6', '#d97706', '#db2777', '#0f766e'];
    const text = name ?? '';
    let hash = 0;
    for (let i = 0; i < text.length; i += 1) {
      hash = (hash * 31 + text.charCodeAt(i)) | 0;
    }
    return palette[Math.abs(hash) % palette.length];
  }

  function initials(name: string | null) {
    return (
      Array.from(name?.trim() ?? '')
        .slice(0, 2)
        .join('')
        .toLocaleUpperCase('id-ID') || '??'
    );
  }

  function senderLabel(message: (typeof messages)[number]) {
    return message.sender_name?.trim() || (message.is_from_me ? 'Saya' : 'Pengirim');
  }

  function isGroupEntity(entity: (typeof entities)[number]) {
    return entity.kind === ModelsEnums.KindGroup || entity.kind === ModelsEnums.KindCommunity;
  }

  function chatTypeLabel(chatType: string | null) {
    switch (chatType) {
      case ModelsEnums.ChatCurhat:
        return 'Curhat';
      case ModelsEnums.ChatBiasa:
        return 'Obrolan biasa';
      case ModelsEnums.ChatPekerjaan:
        return 'Pekerjaan';
      case ModelsEnums.ChatProductive:
        return 'Produktif';
      case ModelsEnums.ChatTransaksional:
        return 'Transaksional';
      case ModelsEnums.ChatAncaman:
        return 'Ancaman';
      case ModelsEnums.ChatSpam:
        return 'Spam';
      default:
        return 'Jenis tidak diketahui';
    }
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

  function latestPreview(entity: (typeof entities)[number]) {
    const latest = latestMessage(entity);
    if (!latest) return 'Belum ada pesan tersimpan';
    if (latest.text?.trim()) return latest.text.trim();
    return 'Media';
  }

  // Pessimistic update via MessageDataState.Update (state & sessionStorage berubah hanya jika status === 200)
  async function markSeen(messageId: string) {
    if (!messageId || markedSeenIds.has(messageId)) return;
    const message = MessagesChat.messages?.[messageId];
    if (!message || isSeen(message)) return;

    markedSeenIds.add(messageId);

    try {
      const status = await MessagesChat.Update({ id: messageId, seen: true });
      if (status !== 200) {
        markedSeenIds.delete(messageId);
      }
    } catch {
      markedSeenIds.delete(messageId);
    }
  }

  function observeVisibleMessage(node: HTMLElement, params: { id: string | null; seen: boolean }) {
    let currentId = params.id;
    let currentSeen = params.seen;

    const attach = () => {
      if (seenObserver && currentId && !currentSeen) {
        node.dataset.msgId = currentId;
        seenObserver.observe(node);
      }
    };

    const detach = () => {
      if (seenObserver) {
        seenObserver.unobserve(node);
      }
    };

    attach();

    return {
      update(next: { id: string | null; seen: boolean }) {
        detach();
        currentId = next.id;
        currentSeen = next.seen;
        attach();
      },
      destroy() {
        detach();
      },
    };
  }

  const visibleEntities = $derived.by(() => {
    const query = pageState.view.searchQuery.trim().toLowerCase();
    return entities
      .filter(
        (entity) =>
          pageState.view.activeTab === 'Semua' ||
          categoryOf(entity.kind) === pageState.view.activeTab,
      )
      .filter((entity) => {
        const name = entity.display_name ?? entity.nomor ?? entity.wa_jid ?? '';
        const latest = latestMessage(entity);
        const textMatches =
          !query ||
          `${name} ${latest?.text ?? ''} ${entity.relation ?? ''}`.toLowerCase().includes(query);
        const relationMatches =
          pageState.view.relationFilter === 'SEMUA' ||
          entity.relation === pageState.view.relationFilter;
        const typeMatches =
          pageState.view.chatTypeFilter === 'SEMUA' ||
          latest?.chat_type === pageState.view.chatTypeFilter;
        const urgencyMatches =
          pageState.view.urgencyFilter !== ModelsEnums.Urgent || entityHasAnyUrgent(entity);
        return textMatches && relationMatches && typeMatches && urgencyMatches;
      })
      .sort((a, b) => {
        // 1. Urgent yang belum dilihat selalu di paling atas
        const urgentDiff =
          Number(entityUnseenUrgentCount(b) > 0) - Number(entityUnseenUrgentCount(a) > 0);
        if (urgentDiff !== 0) return urgentDiff;

        // 2. Total bobot pesan yang BELUM dilihat (lebih kuat)
        const unseenDiff = entityUnseenWeight(b) - entityUnseenWeight(a);
        if (unseenDiff !== 0) return unseenDiff;

        // 3. Total bobot pesan yang SUDAH dilihat (lebih lemah)
        const seenDiff = entitySeenWeight(b) - entitySeenWeight(a);
        if (seenDiff !== 0) return seenDiff;

        // 4. Waktu pesan terbaru
        return (
          timestamp(latestMessage(b)?.created_at ?? null) -
          timestamp(latestMessage(a)?.created_at ?? null)
        );
      });
  });

  const selectedEntity = $derived(
    visibleEntities.find((entity) => entity.id === pageState.view.selectedRoomId) ??
      visibleEntities[0] ??
      null,
  );

  const selectedMessages = $derived.by(() => {
    if (!selectedEntity) return [];
    let lastDay = '';
    return messagesFor(selectedEntity).map((message) => {
      const { totalWeight: msgWeight } = messageWeights(message, selectedEntity);
      const colorScore = messageColorScore(message, selectedEntity);
      const currentDay = dayKey(message.created_at);
      const showDayDivider = Boolean(currentDay) && currentDay !== lastDay;
      if (currentDay) lastDay = currentDay;
      const media = message.id ? (MediaChat.medias?.[message.id] ?? null) : null;
      return {
        message,
        msgWeight,
        seen: isSeen(message),
        bubbleStyle: priorityStyle(colorScore, message.urgency),
        media,
        hasText: Boolean(message.text?.trim()),
        hasMedia: Boolean(message.has_media || media?.media_url || message.media?.length),
        showDayDivider,
        dayText: showDayDivider ? dayLabel(message.created_at) : '',
      };
    });
  });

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

    for (const node of root.querySelectorAll<HTMLElement>('[data-msg-id]')) {
      const msgId = node.dataset.msgId;
      const message = msgId ? MessagesChat.messages?.[msgId] : undefined;
      if (msgId && message && !isSeen(message)) {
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

  $effect(() => {
    const roomParam = page.url.searchParams.get('room');
    if (!roomParam) return;
    const room = entities.find((entity) => entity.id === roomParam || entity.wa_jid === roomParam);
    if (room?.id) pageState.applyRoomFromQuery(room.id);
  });

  $effect(() => {
    const entity = selectedEntity;
    const userId = UsersDataState.u?.id;
    if (!entity?.wa_jid || !userId) {
      messageLoadStatus = '';
      return;
    }

    let active = true;
    messageLoadStatus = 'Memuat pesan...';
    void MessagesChat.GetByChatJid(entity.wa_jid, userId)
      .then((status) => {
        if (!active) return;
        messageLoadStatus = status === 200 ? '' : `Gagal memuat pesan chat (${status}).`;
      })
      .catch((error: unknown) => {
        if (!active) return;
        messageLoadStatus = `Gagal memuat pesan chat: ${
          error instanceof Error ? error.message : 'Kesalahan tidak diketahui'
        }`;
      });

    return () => {
      active = false;
    };
  });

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

  async function submitScheduled() {
    const form = pageState.view.scheduledForm;
    const targetName = form.target.trim().toLowerCase();
    const target = entities.find((entity) =>
      [entity.display_name, entity.nomor, entity.wa_jid].some(
        (value) => value?.toLowerCase() === targetName,
      ),
    );
    const scheduledAt = new Date(form.scheduleLabel);
    if (!target?.wa_jid || !target.kind || !target.id) {
      statusMessage = 'Pilih tujuan yang sudah terdaftar di Relasi.';
      return;
    }
    if (!form.message.trim() || !form.scheduleLabel || Number.isNaN(scheduledAt.getTime())) {
      statusMessage = 'Isi waktu jadwal dan pesan yang valid.';
      return;
    }
    const payload = {
      user_id: UsersDataState.u?.id,
      target_jid: target.wa_jid,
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
      item.display_name ?? item.nomor?.toString() ?? item.target_jid ?? '';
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
            {#each ModelsEnums.RelationLabelValues as relation}
              <option value={relation}>{relation}</option>
            {/each}
          </select>
          <select
            aria-label="Filter jenis"
            class="h-[34px] rounded-lg border border-[#d1d7db] bg-white px-2 text-[12px] text-[#111b21]"
            bind:value={pageState.view.chatTypeFilter}
          >
            <option value="SEMUA">Semua jenis</option>
            {#each ModelsEnums.ChatTypeValues as chatType}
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
      {#each visibleEntities as entity (entity.id)}
        {@const latest = latestMessage(entity)}
        {@const unseenWeight = entityUnseenWeight(entity)}
        {@const seenWeight = entitySeenWeight(entity)}
        {@const colorScore = entityColorScore(entity)}
        {@const unseenUrgentCount = entityUnseenUrgentCount(entity)}
        {@const hasUnseenUrgent = unseenUrgentCount > 0}
        {@const hasAnyUrgent = entityHasAnyUrgent(entity)}
        {@const accent = priorityStyle(colorScore, hasAnyUrgent ? ModelsEnums.Urgent : null)}
        {@const weightBadge = priorityStyle(colorScore, null)}
        {@const name = entity.display_name ?? entity.nomor ?? entity.wa_jid ?? 'Tanpa nama'}
        {@const isSelected = !pageState.view.showScheduled && selectedEntity?.id === entity.id}
        {@const unseenCount = entityUnseenCount(entity)}

        <button
          type="button"
          class="relative flex w-full cursor-pointer items-center gap-3 border-0 border-b border-[#f0f2f5] px-3 py-2.5 text-left transition-colors {isSelected
            ? 'bg-[#f0f2f5]'
            : 'bg-white hover:bg-[#f5f6f6]'}"
          style:box-shadow={isSelected || hasAnyUrgent || colorScore >= 7
            ? `inset 3px 0 0 ${accent.border}`
            : 'none'}
          onclick={() => pageState.selectRoom(entity.id ?? '')}
        >
          <span
            class="flex h-12 w-12 flex-none items-center justify-center rounded-full text-[15px] font-semibold text-white"
            style:background-color={avatarBg(name)}
          >
            {initials(name)}
          </span>

          <div class="flex min-w-0 flex-1 flex-col gap-0.5">
            <div class="flex items-center justify-between gap-2">
              <b class="truncate text-[15px] font-medium text-[#111b21]">{name}</b>
              <span
                class="flex-none text-[11px] {hasUnseenUrgent
                  ? 'font-semibold text-[#b91c1c]'
                  : 'text-[#667781]'}"
              >
                {clockLabel(latest?.created_at ?? null)}
              </span>
            </div>

            <div class="flex items-center justify-between gap-2">
              <span class="truncate text-[13px] text-[#667781]">
                {#if latest?.is_from_me}
                  <span class="mr-0.5 text-[#53bdeb]">✓✓</span>
                {/if}
                {latestPreview(entity)}
              </span>
              {#if unseenCount > 0}
                <span
                  aria-label="{unseenCount} pesan belum dilihat"
                  class="flex h-5 min-w-[20px] flex-none items-center justify-center rounded-full px-1.5 text-[11px] font-semibold text-white"
                  style:background-color={hasUnseenUrgent ? '#b91c1c' : '#008069'}
                >
                  {unseenCount}
                </span>
              {/if}
            </div>

            <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px]">
              {#if hasUnseenUrgent}
                <span
                  class="rounded border border-[#b91c1c] bg-[#fee2e2] px-1.5 py-0.5 font-semibold text-[#7f1d1d]"
                >
                  URGENT ({unseenUrgentCount})
                </span>
              {:else if hasAnyUrgent}
                <span
                  class="rounded border border-[#b91c1c] bg-[#fee2e2] px-1.5 py-0.5 font-semibold text-[#7f1d1d] opacity-75"
                >
                  URGENT · seen
                </span>
              {/if}

              {#if unseenWeight > 0}
                <span
                  class="rounded px-1.5 py-0.5 font-semibold"
                  style:background-color={weightBadge.background}
                  style:color={weightBadge.metadataColor}
                  style:border={`1px solid ${weightBadge.border}`}
                >
                  Baru {unseenWeight}
                </span>
              {/if}

              {#if seenWeight > 0}
                <span
                  class="rounded border border-[#d1d7db] bg-[#f0f2f5] px-1.5 py-0.5 font-medium text-[#667781]"
                >
                  Seen {seenWeight}
                </span>
              {/if}

              <span class="truncate font-medium text-[#667781]">
                {entity.relation ?? 'UNKNOWN'} · {categoryOf(entity.kind)}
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
                {item.display_name ?? item.target_jid ?? 'Tujuan tidak diketahui'}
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
            {#each entities as entity (entity.id)}
              <option value={entity.display_name ?? entity.nomor ?? entity.wa_jid ?? ''}></option>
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
  {:else if selectedEntity}
    {@const headerName =
      selectedEntity.display_name ?? selectedEntity.nomor ?? selectedEntity.wa_jid ?? 'Chat'}
    {@const headerUnseen = entityUnseenWeight(selectedEntity)}
    {@const headerSeen = entitySeenWeight(selectedEntity)}
    {@const headerColorScore = entityColorScore(selectedEntity)}
    {@const headerUnseenUrgentCount = entityUnseenUrgentCount(selectedEntity)}
    {@const headerHasUnseenUrgent = headerUnseenUrgentCount > 0}
    {@const headerHasAnyUrgent = entityHasAnyUrgent(selectedEntity)}
    {@const headerWeightStyle = priorityStyle(headerColorScore, null)}

    <section class="flex min-h-0 min-w-0 flex-1 flex-col bg-[#efeae2]">
      <header
        class="flex h-[60px] flex-none items-center justify-between gap-3 border-b border-[#d1d7db] bg-[#f0f2f5] px-4"
      >
        <div class="flex min-w-0 items-center gap-3">
          <span
            class="flex h-10 w-10 flex-none items-center justify-center rounded-full text-[13px] font-semibold text-white"
            style:background-color={avatarBg(headerName)}
          >
            {initials(headerName)}
          </span>
          <div class="min-w-0">
            <div class="truncate text-[15px] font-semibold text-[#111b21]">{headerName}</div>
            <div class="truncate text-[12px] text-[#667781]">
              {selectedEntity.relation ?? 'UNKNOWN'} · {categoryOf(selectedEntity.kind)}
            </div>
          </div>
        </div>

        <div class="flex flex-none items-center gap-1.5">
          {#if headerHasUnseenUrgent}
            <span
              class="rounded-full border border-[#b91c1c] bg-[#fee2e2] px-2.5 py-1 text-[11px] font-semibold text-[#7f1d1d]"
            >
              URGENT ({headerUnseenUrgentCount})
            </span>
          {:else if headerHasAnyUrgent}
            <span
              class="rounded-full border border-[#b91c1c] bg-[#fee2e2] px-2.5 py-1 text-[11px] font-semibold text-[#7f1d1d] opacity-75"
            >
              URGENT · seen
            </span>
          {/if}

          {#if headerUnseen > 0}
            <span
              class="rounded-full px-2.5 py-1 text-[11px] font-semibold"
              style:background-color={headerWeightStyle.background}
              style:color={headerWeightStyle.metadataColor}
              style:border={`1px solid ${headerWeightStyle.border}`}
            >
              Baru {headerUnseen}
            </span>
          {/if}

          <span
            class="rounded-full border border-[#d1d7db] bg-white px-2.5 py-1 text-[11px] font-medium text-[#667781]"
          >
            Seen {headerSeen}
          </span>
        </div>
      </header>

      <div
        bind:this={chatContainerEl}
        class="flex min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto px-[6%] py-4"
        style="background-color:#efeae2;background-image:radial-gradient(rgba(11,20,26,0.045) 1px, transparent 1px);background-size:20px 20px;"
      >
        {#each selectedMessages as item (item.message.id)}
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
            class="flex w-full items-end gap-2 {item.message.is_from_me
              ? 'justify-end'
              : 'justify-start'}"
          >
            {#if isGroupEntity(selectedEntity) && !item.message.is_from_me}
              <span
                aria-label="Inisial {senderLabel(item.message)}"
                class="mb-0.5 flex h-7 w-7 flex-none items-center justify-center rounded-full text-[10px] font-bold text-white"
                style:background-color={avatarBg(senderLabel(item.message))}
              >
                {initials(senderLabel(item.message))}
              </span>
            {/if}

            <div
              class="max-w-[74%] whitespace-pre-wrap break-words rounded-lg border px-2.5 pb-1.5 pt-1.5 text-[14px] leading-[1.35] shadow-[0_1px_0.5px_rgba(11,20,26,0.13)] {item
                .message.is_from_me
                ? 'rounded-tr-none'
                : 'rounded-tl-none'}"
              style:background-color={item.bubbleStyle.background}
              style:border-color={item.bubbleStyle.border}
              style:color={item.bubbleStyle.color}
            >
              {#if isGroupEntity(selectedEntity) && !item.message.is_from_me}
                <div
                  class="mb-0.5 text-[12px] font-semibold"
                  style:color={avatarBg(senderLabel(item.message))}
                >
                  {senderLabel(item.message)}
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
                  {#if item.message.is_from_me}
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
              {messageLoadStatus === 'Memuat pesan...'
                ? 'Memuat pesan...'
                : 'Belum ada pesan tersimpan untuk chat ini.'}
            </span>
          </div>
        {/each}

        {#if messageLoadStatus && messageLoadStatus !== 'Memuat pesan...'}
          <p role="alert" class="m-0 text-center text-[12px] font-medium text-red-700">
            {messageLoadStatus}
          </p>
        {/if}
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
