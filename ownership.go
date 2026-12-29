package main

// Called with roomMutex held. Only the active tab can change or release an avatar.
func (r *Room) claimCinema(c *Client) bool {
	if owner := r.cinemaOwners[c.userID]; owner != nil && owner != c {
		return false
	}
	if r.cinemaOwners == nil {
		r.cinemaOwners = map[string]*Client{}
	}
	r.cinemaOwners[c.userID] = c
	return true
}

func (r *Room) releaseCinema(c *Client) bool {
	if owner := r.cinemaOwners[c.userID]; owner != nil && owner != c {
		return false
	}
	delete(r.cinemaOwners, c.userID)
	delete(r.party.offers, c.userID)
	for id, o := range r.party.offers {
		if o.Target == c.userID {
			delete(r.party.offers, id)
		}
	}
	return true
}

func (r *Room) otherPublisher(c *Client) bool {
	return r.publisher != nil && r.publisher != c && r.CurrentStreamerID == c.userID
}
