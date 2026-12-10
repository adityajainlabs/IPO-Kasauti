// Shapes of the IPOLagao API (backend-go, docs/api.md). Only fields the site uses.

export type IpoStatus = 'open' | 'upcoming' | 'closed' | 'listed' | 'archived';
export type Board = 'mainboard' | 'sme';

export interface IpoSummary {
  id: string;
  company_name: string;
  symbol: string;
  board: Board;
  status: IpoStatus;
  price_min: number | null;
  price_max: number | null;
  lot_size: number | null;
  min_bid_quantity: number | null;
  open_date: string | null;
  close_date: string | null;
  issue_size_shares: number | null;
  registrar_name: string | null;
  expected_allotment_date: string | null;
  expected_listing_date: string | null;
  min_investment: number | null;
  logo_url: string | null;
  initials: string;
}

export interface IpoDetail extends IpoSummary {
  isin: string | null;
  issue_type: string | null;
  issue_price: number | null;
  face_value: number | null;
  fresh_issue_shares: number | null;
  ofs_shares: number | null;
  fresh_issue_amount: number | null;
  ofs_amount: number | null;
  pricing_method: string | null;
  allotment_date: string | null;
  listing_date: string | null;
  registrar: string | null;
  lead_managers: string[] | null;
  rhp_url: string | null;
  updated_at: string | null;
  website?: string | null;
}

export interface SubscriptionRow {
  category: string;
  sub_category: string | null;
  quantity: number;
  bid_count: number;
  captured_at: string;
}
export interface Subscription { ipo_id: string; captured_at: string | null; categories: SubscriptionRow[] }

export type CalendarEventKind = 'open' | 'close' | 'expected_allotment' | 'expected_listing';
export interface CalendarDay {
  date: string;
  events: { event: CalendarEventKind; ipo_id: string; symbol: string; company_name: string; board: Board; logo_url: string | null; initials?: string }[];
}
export interface Calendar { from: string; to: string; days: CalendarDay[] }

export interface Me { user_id: string; email_masked: string; can_apply: boolean; is_admin: boolean }

export type AppStatus = 'queued' | 'submitting' | 'pending' | 'submitted' | 'failed' | 'cancelled';
export type PaymentState = 'mandate_pending' | 'blocked' | 'failed' | 'released';

export interface Application {
  id: string;
  application_number: string;
  ipo_id: string;
  symbol: string;
  status: AppStatus;
  queued_for: string | null;
  message: string | null;
  fail_code: string | null;
  dry_run: boolean;
  category: string;
  ca_code: string;
  amount: number;
  pan_masked: string;
  upi_masked: string;
  upi: string | null;
  nse: {
    status: string | null;
    reason_code: number | null;
    reason: string | null;
    dp_verification: 'pending' | 'success' | 'failed' | null;
    dp_ver_reason: string | null;
    upi_payment_status: number | null;
    upi_amount_blocked: number | null;
    payment_state: PaymentState | null;
    checked_at: string | null;
  };
  cancel_requested_at: string | null;
  allotment: Allotment;
  bids: { bid_no: number; quantity: number; at_cut_off: boolean; price: number | null; amount: number; bid_reference_number: string | null; status: string | null; reason: string | null }[];
  created_at: string;
  updated_at: string;
}

export interface Allotment {
  status: 'allotted' | 'not_allotted' | 'not_available';
  allotted_quantity: number | null;
  price: number | null;
  amount: number | null;
  checked_at: string | null;
  dry_run: boolean;
}

export interface ApplyBody {
  ipo_id: string;
  bids: { quantity: number; at_cut_off: boolean; price?: number }[];
  investor: { pan: string; depository: 'NSDL' | 'CDSL'; dp_id?: string; client_ben_id: string; upi: string; client_name: string };
}
