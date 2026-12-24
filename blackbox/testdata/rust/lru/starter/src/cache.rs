use std::hash::Hash;
use std::marker::PhantomData;

pub struct Cache<K, V> {
    entries: PhantomData<(K, V)>,
}

impl<K: Eq + Hash + Clone, V> Cache<K, V> {
    pub fn new(_capacity: usize) -> Self {
        todo!()
    }

    pub fn len(&self) -> usize {
        todo!()
    }

    pub fn get(&mut self, _key: &K) -> Option<&V> {
        todo!()
    }

    pub fn put(&mut self, _key: K, _value: V) {
        todo!()
    }
}
