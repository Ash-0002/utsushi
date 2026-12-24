/** One import for every admin screen. Mirrors src/components/ui/index.ts. */

export { AdminShell } from './AdminShell';
export { AdminLoginForm, safeNext } from './AdminLoginForm';
export { ConfirmButton } from './ConfirmButton';
export type { ConfirmButtonProps } from './ConfirmButton';
export {
  EmptyPanel,
  ErrorPanel,
  LoadingRows,
  LoadingTiles,
  Notice,
  OrderStatusPill,
  PageHeader,
  Pager,
  Panel,
  PaymentStatusPill,
  QuoteStatusPill,
  StatTile,
} from './Chrome';
export {
  Checkbox,
  DetailRow,
  PaiseField,
  Textarea,
  paiseToRupeeInput,
  rupeesToPaise,
} from './Field';
export type { PaiseFieldProps, TextareaProps } from './Field';
export { OrderPaymentControl, OrderStatusControl, OrderTimeline } from './OrderControls';
export { OrderChecklist } from './OrderChecklist';
export { OrderQuickPanel, OrderQuickToggle, orderProgress } from './OrderQuickView';
export { ManualOrderForm } from './ManualOrderForm';
export { FilterBar } from './FilterBar';
export type { FilterBarProps } from './FilterBar';
export { ImageUploadButton } from './ImageUploadButton';
export type { UploadedImage } from './ImageUploadButton';
export { ProductForm } from './ProductForm';
export type { ProductFormProps } from './ProductForm';
export {
  ORDER_STATUSES,
  ORDER_TRANSITIONS,
  PAYMENT_STATUSES,
  UNFULFILLED,
  daysSince,
  formatDay,
  formatMinutes,
  formatWhen,
  isDestructiveTransition,
  isUnfulfilled,
  nextStatuses,
  orderTone,
  paymentTone,
  quoteTone,
  slugify,
  transitionLabel,
} from './order-state';
