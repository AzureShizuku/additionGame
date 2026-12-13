import { create } from 'zustand';
import type {
  CounterRef,
  DamageAllocation,
  TargetRef,
  TouchPreview,
} from '../../bindings/additiongame/internal/game/models';

export type SceneName = 'home' | 'localSetup' | 'lobby' | 'replay' | 'battle';

interface UIState {
  scene: SceneName;
  showRules: boolean;
  showSettings: boolean;

  selectedSource: CounterRef | null;
  selectedTarget: CounterRef | null;
  touchPreview: TouchPreview | null;

  selectedAttackTargets: TargetRef[];
  splitAllocations: DamageAllocation[];
  selectedSwapCounter: CounterRef | null;

  setScene: (scene: SceneName) => void;
  setShowRules: (open: boolean) => void;
  setShowSettings: (open: boolean) => void;

  setSelectedSource: (ref: CounterRef | null) => void;
  setSelectedTarget: (ref: CounterRef | null, preview: TouchPreview | null) => void;

  toggleAttackTarget: (target: TargetRef, maxTargets: number) => void;
  adjustSplitAllocation: (target: TargetRef, delta: number, totalDamage: number, maxTargets: number) => void;
  setSelectedSwapCounter: (ref: CounterRef | null) => void;

  clearSelections: () => void;
}

export function sameTargetRef(a: TargetRef, b: TargetRef): boolean {
  return a.kind === b.kind && a.playerId === b.playerId && (a.resourceId ?? '') === (b.resourceId ?? '');
}

export const useUIStore = create<UIState>((set) => ({
  scene: 'home',
  showRules: false,
  showSettings: false,

  selectedSource: null,
  selectedTarget: null,
  touchPreview: null,

  selectedAttackTargets: [],
  splitAllocations: [],
  selectedSwapCounter: null,

  setScene: (scene) => set({ scene }),
  setShowRules: (showRules) => set({ showRules }),
  setShowSettings: (showSettings) => set({ showSettings }),

  setSelectedSource: (selectedSource) =>
    set({ selectedSource, selectedTarget: null, touchPreview: null }),

  setSelectedTarget: (selectedTarget, touchPreview) =>
    set({ selectedTarget, touchPreview }),

  toggleAttackTarget: (target, maxTargets) =>
    set((state) => {
      const idx = state.selectedAttackTargets.findIndex((t) => sameTargetRef(t, target));
      if (idx >= 0) {
        return {
          selectedAttackTargets: state.selectedAttackTargets.filter((_, i) => i !== idx),
        };
      }
      if (maxTargets === 1) {
        return { selectedAttackTargets: [target] };
      }
      if (state.selectedAttackTargets.length >= maxTargets) {
        return state;
      }
      return { selectedAttackTargets: [...state.selectedAttackTargets, target] };
    }),

  adjustSplitAllocation: (target, delta, totalDamage, maxTargets) =>
    set((state) => {
      const currentTotal = state.splitAllocations.reduce((sum, a) => sum + a.amount, 0);
      const idx = state.splitAllocations.findIndex((a) => sameTargetRef(a.target, target));
      if (delta > 0) {
        if (currentTotal + delta > totalDamage) return state;
        if (idx >= 0) {
          const next = state.splitAllocations.map((a, i) =>
            i === idx ? { ...a, amount: a.amount + delta } : a,
          );
          return { splitAllocations: next };
        }
        if (state.splitAllocations.length >= maxTargets) return state;
        return { splitAllocations: [...state.splitAllocations, { target, amount: delta }] };
      }
      if (delta < 0 && idx >= 0) {
        const nextAmt = state.splitAllocations[idx].amount + delta;
        if (nextAmt <= 0) {
          return { splitAllocations: state.splitAllocations.filter((_, i) => i !== idx) };
        }
        return {
          splitAllocations: state.splitAllocations.map((a, i) =>
            i === idx ? { ...a, amount: nextAmt } : a,
          ),
        };
      }
      return state;
    }),

  setSelectedSwapCounter: (selectedSwapCounter) => set({ selectedSwapCounter }),

  clearSelections: () =>
    set({
      selectedSource: null,
      selectedTarget: null,
      touchPreview: null,
      selectedAttackTargets: [],
      splitAllocations: [],
      selectedSwapCounter: null,
    }),
}));
