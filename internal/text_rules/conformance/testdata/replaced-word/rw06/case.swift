func fetchRemote(ormRows: Int, drizzled: Bool) -> Int {
    drizzled ? ormRows : 0
}
