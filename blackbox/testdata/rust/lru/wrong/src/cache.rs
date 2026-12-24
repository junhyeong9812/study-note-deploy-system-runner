use std::collections::HashMap;
use std::hash::Hash;

const NONE: usize = usize::MAX;

struct Slot<K, V> {
    key: K,
    value: V,
    previous: usize,
    next: usize,
}

pub struct Cache<K, V> {
    capacity: usize,
    slot_of: HashMap<K, usize>,
    slots: Vec<Slot<K, V>>,
    oldest: usize,
    newest: usize,
}

impl<K: Eq + Hash + Clone, V> Cache<K, V> {
    pub fn new(capacity: usize) -> Self {
        crate::on_new();
        assert!(capacity > 0, "capacity must be positive");
        Cache { capacity, slot_of: HashMap::new(), slots: Vec::new(), oldest: NONE, newest: NONE }
    }

    pub fn len(&self) -> usize {
        crate::on_len();
        self.slot_of.len()
    }

    pub fn get(&mut self, key: &K) -> Option<&V> {
        let slot = *self.slot_of.get(key)?;
        self.unlink(slot);
        self.link_newest(slot);
        Some(&self.slots[slot].value)
    }

    pub fn put(&mut self, key: K, value: V) {
        if let Some(&slot) = self.slot_of.get(&key) {
            self.slots[slot].value = value;
            self.unlink(slot);
            self.link_newest(slot);
            return;
        }
        let filled = Slot { key: key.clone(), value, previous: NONE, next: NONE };
        let slot = if self.slots.len() == self.capacity {
            let evicted = self.newest; // 틀림: 축출이 거꾸로다
            self.unlink(evicted);
            let old = std::mem::replace(&mut self.slots[evicted], filled);
            self.slot_of.remove(&old.key);
            evicted
        } else {
            self.slots.push(filled);
            self.slots.len() - 1
        };
        self.slot_of.insert(key, slot);
        self.link_newest(slot);
    }

    fn unlink(&mut self, slot: usize) {
        let (previous, next) = (self.slots[slot].previous, self.slots[slot].next);
        if previous == NONE { self.oldest = next } else { self.slots[previous].next = next }
        if next == NONE { self.newest = previous } else { self.slots[next].previous = previous }
    }

    fn link_newest(&mut self, slot: usize) {
        self.slots[slot].previous = self.newest;
        self.slots[slot].next = NONE;
        if self.newest == NONE { self.oldest = slot } else { let newest = self.newest; self.slots[newest].next = slot }
        self.newest = slot;
    }
}
