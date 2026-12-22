import { useEffect, useState, type CSSProperties, type ReactNode } from 'react';
import { Check, ChevronDown, ListFilter, Search, X } from 'lucide-react';
import { useFilesT } from '../filesText';
import { useT } from '../i18n';
import { Popover } from './ui';

export type IndexFilterKey = 'school' | 'pipeline' | 'stage' | 'source' | 'docType' | 'assignedBy';

export interface FilterOption {
  value: string;
  label: string;
  count?: number;
  group?: string;
}

export interface FilterFieldDef {
  key: IndexFilterKey;
  label: string;
  color: string;
  options: FilterOption[];
}

interface IndexFilterBarProps {
  fields: FilterFieldDef[];
  activeKeys: IndexFilterKey[];
  values: Record<IndexFilterKey, string>;
  searchInput: string;
  onSearchChange: (v: string) => void;
  onAddField: (key: IndexFilterKey) => void;
  onChangeValue: (key: IndexFilterKey, value: string) => void;
  onRemoveField: (key: IndexFilterKey) => void;
  onClearAll: () => void;
  rightSlot: ReactNode;
}

function FilterPill({
  field,
  value,
  isOpen,
  setOpen,
  onSelect,
  onRemove,
}: {
  field: FilterFieldDef;
  value: string;
  isOpen: boolean;
  setOpen: (v: boolean) => void;
  onSelect: (v: string) => void;
  onRemove: () => void;
}) {
  const { t } = useT();
  const ft = useFilesT();
  const [q, setQ] = useState('');

  useEffect(() => {
    setQ('');
  }, [isOpen]);

  const selectedLabel = value ? field.options.find((o) => o.value === value)?.label || value : '';
  const needle = q.trim().toLowerCase();
  const visible = needle
    ? field.options.filter(
        (o) =>
          o.label.toLowerCase().includes(needle) ||
          (o.group ? o.group.toLowerCase().includes(needle) : false),
      )
    : field.options;

  let lastGroup = '';

  return (
    <Popover
      open={isOpen}
      setOpen={setOpen}
      width={280}
      portal
      trigger={
        <span
          className={`fchip ${!value ? 'fchip-empty' : ''}`}
          style={{ '--fc': field.color } as CSSProperties}
        >
          <button
            type="button"
            className="fchip-main fs-fchip-main"
            aria-expanded={isOpen}
            aria-haspopup="listbox"
            onClick={() => setOpen(!isOpen)}
          >
            <span className="fs-fchip-text">
              <b>{field.label}</b>{' '}
              <span className={!value ? 'fs-fchip-ph' : ''}>{selectedLabel || ft.chooseValue}</span>
            </span>
            <ChevronDown size={13} className="fs-fchip-caret" />
          </button>
          <button
            type="button"
            className="fchip-x"
            aria-label={`${t.remove}: ${field.label}`}
            onClick={onRemove}
          >
            <X size={13} />
          </button>
        </span>
      }
    >
      <div className="fs-filter-pop">
        {field.options.length > 6 && (
          <div className="picker-search">
            <Search size={14} />
            <input
              autoFocus
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder={t.search}
              aria-label={t.search}
            />
          </div>
        )}
        <div className="fs-filter-list" role="listbox" aria-label={field.label}>
          {visible.length === 0 ? (
            <div className="fs-filter-empty">{ft.noOptions}</div>
          ) : (
            visible.map((opt) => {
              const groupHead = opt.group && opt.group !== lastGroup ? (lastGroup = opt.group) : null;
              const selected = opt.value === value;
              return (
                <div key={`${opt.group || ''}:${opt.value}`}>
                  {groupHead && <div className="menu-label">{groupHead}</div>}
                  <button
                    type="button"
                    role="option"
                    aria-selected={selected}
                    className={`menu-item fs-filter-opt ${selected ? 'on' : ''}`}
                    onClick={() => {
                      onSelect(opt.value);
                      setOpen(false);
                    }}
                  >
                    <span className="fs-filter-opt-label">{opt.label}</span>
                    {opt.count !== undefined && <span className="fs-filter-count">{opt.count}</span>}
                    {selected && <Check size={14} className="fs-filter-check" />}
                  </button>
                </div>
              );
            })
          )}
        </div>
      </div>
    </Popover>
  );
}

export function IndexFilterBar({
  fields,
  activeKeys,
  values,
  searchInput,
  onSearchChange,
  onAddField,
  onChangeValue,
  onRemoveField,
  onClearAll,
  rightSlot,
}: IndexFilterBarProps) {
  const { t } = useT();
  const ft = useFilesT();
  const [menuOpen, setMenuOpen] = useState(false);
  const [openChipKey, setOpenChipKey] = useState<IndexFilterKey | null>(null);
  const visibleActiveKeys = activeKeys.filter((k) => fields.some((f) => f.key === k));

  return (
    <div className="toolbar">
      <div className="tb-row">
        <div className="tb-group tb-find">
          <div className="toolbar-search">
            <Search size={15} />
            <input
              value={searchInput}
              onChange={(e) => onSearchChange(e.target.value)}
              placeholder={ft.searchPh}
              aria-label={ft.searchPh}
            />
            {searchInput && (
              <button
                type="button"
                className="icon-btn icon-btn-xs"
                aria-label={ft.clear}
                onClick={() => onSearchChange('')}
              >
                <X size={14} />
              </button>
            )}
          </div>

          <Popover
            open={menuOpen}
            setOpen={setMenuOpen}
            width={230}
            trigger={
              <button
                type="button"
                className={`btn btn-sm ${visibleActiveKeys.length > 0 ? 'btn-on' : ''}`}
                aria-expanded={menuOpen}
                aria-haspopup="menu"
                title={t.addFilter}
                onClick={() => setMenuOpen((o) => !o)}
              >
                <ListFilter size={15} /> {t.filter}
                {visibleActiveKeys.length > 0 && <span className="btn-n">{visibleActiveKeys.length}</span>}
              </button>
            }
          >
            <div className="menu" role="menu">
              {fields.map((f) => {
                const active = activeKeys.includes(f.key);
                return (
                  <button
                    key={f.key}
                    type="button"
                    role="menuitem"
                    className="menu-item"
                    onClick={() => {
                      onAddField(f.key);
                      setMenuOpen(false);
                      setOpenChipKey(f.key);
                    }}
                  >
                    <span className="fs-field-dot" style={{ background: f.color }} />
                    <span>{f.label}</span>
                    {active && <Check size={14} className="fs-field-check" />}
                  </button>
                );
              })}
            </div>
          </Popover>
        </div>

        <div className="tb-group fs-index-group-ctrl">{rightSlot}</div>
      </div>

      {visibleActiveKeys.length > 0 && (
        <div className="tb-filters">
          <span className="tb-filters-label">
            <ListFilter size={13} /> {t.filteredBy}
          </span>
          {visibleActiveKeys.map((key) => {
            const field = fields.find((f) => f.key === key);
            if (!field) return null;
            return (
              <FilterPill
                key={key}
                field={field}
                value={values[key]}
                isOpen={openChipKey === key}
                setOpen={(v) => setOpenChipKey(v ? key : null)}
                onSelect={(v) => onChangeValue(key, v)}
                onRemove={() => {
                  if (openChipKey === key) setOpenChipKey(null);
                  onRemoveField(key);
                }}
              />
            );
          })}
          <button type="button" className="link-btn tb-clear" onClick={onClearAll}>
            {t.clearFilters}
          </button>
        </div>
      )}
    </div>
  );
}
