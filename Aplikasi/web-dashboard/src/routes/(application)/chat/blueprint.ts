export type ChatFilterTab = 'Semua' | 'Personal' | 'Grup' | 'Komunitas';

export interface ScheduledFormState {
  target: string;
  scheduleLabel: string;
  message: string;
}

export interface ChatViewState {
  activeTab: ChatFilterTab;
  searchQuery: string;
  selectedRoomId: string;
  showScheduled: boolean;
  showFilterBar: boolean;
  relationFilter: string;
  chatTypeFilter: string;
  urgencyFilter: string;
  scheduledForm: ScheduledFormState;
}

export class ChatBlueprint {
  readonly tabs: ChatFilterTab[] = ['Semua', 'Personal', 'Grup', 'Komunitas'];
  readonly scoreLegend = [
    { score: 1, bg: '#ffffff', border: '#dde3df', color: '#2f3732' },
    { score: 2, bg: '#f6fef9', border: '#e7f8ed', color: '#2f3732' },
    { score: 3, bg: '#edfdf3', border: '#d5f2df', color: '#2f3732' },
    { score: 4, bg: '#e2fbeb', border: '#bfebcf', color: '#2f3732' },
    { score: 5, bg: '#d5f8e1', border: '#a3e2ba', color: '#2f3732' },
    { score: 6, bg: '#c6f4d6', border: '#7fd6a0', color: '#2f3732' },
    { score: 7, bg: '#b4efc9', border: '#15803d', color: '#2f3732' },
    { score: 8, bg: '#9fe9ba', border: '#137437', color: '#2f3732' },
    { score: 9, bg: '#88e2a9', border: '#116831', color: '#2f3732' },
    { score: 10, bg: '#0e5c2b', border: '#0e5c2b', color: '#fff' },
  ];

  selectRoom(state: ChatViewState, roomId: string) {
    state.selectedRoomId = roomId;
    state.showScheduled = false;
  }
}
