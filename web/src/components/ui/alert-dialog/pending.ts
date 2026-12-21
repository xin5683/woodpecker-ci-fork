import type { InjectionKey, Ref } from 'vue';

export const alertDialogPendingKey: InjectionKey<Ref<boolean>> = Symbol('alert-dialog-pending');
